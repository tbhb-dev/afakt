// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver_test

// The private image goes from a stand-in for the registry, through the server, to a
// worker's cache, over the worker's real routes and client. The worker's side is what a
// named worker prepares an instance with.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/opencontainers/go-digest"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	workerhttp "go.tbhb.dev/afakt/internal/httpapi/worker"
	workloadshttp "go.tbhb.dev/afakt/internal/httpapi/workloads"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/secretstest"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workerapi"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/testutil/vmimagetest"
	"go.tbhb.dev/afakt/sdk/go/worker"
	peoplesdk "go.tbhb.dev/afakt/sdk/go/workloads"
)

const linux = "linux"

// secretWords are what no answer, error or log of the image routes may have: the packages
// token, how it travels, the registry's session, and the signed address of a download.
func secretWords() []string {
	return []string{
		vmimagetest.PrivateToken, "Authorization", "Bearer", "Basic ", "session",
		"signature=", vmimagetest.Storage,
	}
}

// buffer is a log that many goroutines write.
type buffer struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (b *buffer) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	count, err := b.text.Write(data)

	return count, errors.Join(err)
}

func (b *buffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.text.String()
}

// fileRoute counts the requests for files, and breaks off the one that cut names.
type fileRoute struct {
	mu    sync.Mutex
	asked []string
	cut   string
}

func (f *fileRoute) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, digest, file := strings.Cut(request.URL.Path, "/image/files/")

		f.mu.Lock()
		cut := file && digest == f.cut

		if file {
			f.asked = append(f.asked, digest)
		}

		f.mu.Unlock()

		if !cut {
			next.ServeHTTP(writer, request)

			return
		}

		// Half of the file, and then the connection ends.
		next.ServeHTTP(&half{ResponseWriter: writer, size: 0, sent: 0}, request)
	})
}

func (f *fileRoute) reset(cut string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	asked := f.asked
	f.asked, f.cut = nil, cut

	return asked
}

// half takes the whole answer of a handler and sends only the first half of its body.
type half struct {
	http.ResponseWriter

	size int
	sent int
}

func (h *half) Write(data []byte) (int, error) {
	if h.size == 0 {
		h.size = len(data)
	}

	if h.sent == 0 {
		_, err := h.ResponseWriter.Write(data[:len(data)/2])
		if err != nil {
			return 0, errors.Join(err)
		}

		h.sent = len(data) / 2
	}

	return len(data), nil
}

// images is a server with a stand-in for the registry, and a worker that holds an instance
// of the private image.
type images struct {
	*server

	site    *vmimagetest.Private
	grants  *secretstest.WorkloadGrants
	log     *buffer
	files   *fileRoute
	cache   string // The server's.
	image   string // The private image by the digest of its index.
	layer   string // The digest of the image's layer.
	other   string // A second joined worker's ID.
	caller  *atomic.Pointer[string]
	client  workerapi.Client
	claim   workloads.Claim
	created *peoplesdk.Workload
}

// publishLarge puts an image into the registry whose layer is larger than what the worker's
// client buffers, so that only a transfer that streams can bring it over. The layer is an
// archive with one file, which the image runs.
func publishLarge(t *testing.T, registry *vmimagetest.Registry) (ocispec.Descriptor, string) {
	t.Helper()

	var built ocispec.Image

	// An archive starts with the name of its first file.
	content := vmimagetest.Tar(t, []vmimagetest.File{
		{Name: "the layer of the image", Data: strings.Repeat("a", 17<<20)},
	})
	built.OS, built.Architecture = linux, runtime.GOARCH
	built.Config.Cmd = []string{"true"}
	built.RootFS.Type, built.RootFS.DiffIDs = "layers", []digest.Digest{digest.FromBytes(content)}

	config, err := json.Marshal(built)
	check(t, err)

	layer := registry.Put(ocispec.MediaTypeImageLayer, content)
	entry := registry.Manifest(t, registry.Put(ocispec.MediaTypeImageConfig, config), layer)

	var platform ocispec.Platform

	platform.OS, platform.Architecture = linux, runtime.GOARCH
	entry.Platform = &platform

	var index ocispec.Index

	index.SchemaVersion, index.MediaType = 2, ocispec.MediaTypeImageIndex
	index.Manifests = []ocispec.Descriptor{entry}

	data, err := json.Marshal(index)
	check(t, err)

	return registry.Put(ocispec.MediaTypeImageIndex, data), layer.Digest.String()
}

// startImages starts the server with a token, and reserves an instance for the stand-in
// worker.
func startImages(t *testing.T) *images {
	t.Helper()

	site := vmimagetest.PrivateSite(t, runtime.GOARCH)
	index, layer := publishLarge(t, site.Registry)
	site.Registry.Sign(t, index, []byte("a signature"))

	grants := secretstest.NewWorkloadGrants()
	grants.AddImageToken(project, vmimagetest.PrivateToken)

	logged, files, cache := new(buffer), new(fileRoute), t.TempDir()
	log := slog.New(slog.NewTextHandler(logged, nil))
	module, stop := run(t, log, grants, cache, signatures{err: nil}, site)

	workerID := join(t, module.Joins(), "stand-in")
	otherID := join(t, module.Joins(), "other")
	forWorkers := workerRoutes(module, log)

	forPeople, err := workloadshttp.New(workloadshttp.Deps{Workloads: module, Log: log})
	if err != nil {
		panic(err)
	}

	linkMux, wrapped, apiMux := http.NewServeMux(), http.NewServeMux(), http.NewServeMux()
	forWorkers.RegisterHTTP(linkMux)
	forPeople.RegisterHTTP(apiMux)
	wrapped.Handle(workerhttp.ImageFileRoute, files.wrap(linkMux))
	wrapped.Handle("/", linkMux)

	callerID := new(atomic.Pointer[string])
	callerID.Store(&workerID)

	asWorker := func(request *http.Request) (httpserver.Caller, error) {
		caller, err := httpserver.SocketUser(request)
		caller.ID = *callerID.Load()

		return caller, err
	}
	link := serve(t, log, wrapped, "worker-api.sock", asWorker, workerhttp.ImageFileRoute)
	srv := connect(t, link, serve(t, log, apiMux, "afakt.sock", nil))
	srv.stop, srv.id = stop, workerID

	fixture := &images{
		server: srv, site: site, grants: grants, log: logged, files: files, cache: cache,
		image: workloads.PrivateImage + "@" + index.Digest.String(),
		layer: "",
		other: otherID, caller: callerID,
		client: workerapi.New(srv.worker, ""), claim: noClaim(), created: nil,
	}
	fixture.layer = layer
	fixture.reserve(t)

	return fixture
}

func noClaim() workloads.Claim {
	var claim workloads.Claim

	return claim
}

// reserve creates a workload of the private image and takes its reservation.
func (f *images) reserve(t *testing.T) {
	t.Helper()

	of := spec()
	of.Containers[0].Image = f.image

	created, err := f.people.CreateWorkloadWithResponse(t.Context(), of)
	if err != nil || created.JSON201 == nil {
		panic(err)
	}

	f.created = created.JSON201
	offered := f.offered(t, f.created)
	f.claim = workloads.Claim{
		InstanceID: f.created.FirstInstanceID, WorkerID: f.id, Run: 1,
		Reservation: int64(offered.Reservation),
	}
}

// instanceImage is the worker's view of the image of one instance.
type instanceImage struct {
	client workerapi.Client
	claim  workloads.Claim
	pulled func() // After the server says that it has the image.
}

func (i instanceImage) Pull(ctx context.Context, arch string) (workloads.ImagePull, error) {
	pull, err := i.client.Image(ctx, i.claim, arch)
	if err == nil && pull.Done && i.pulled != nil {
		i.pulled()
	}

	return pull, err
}

func (i instanceImage) Open(ctx context.Context, digest string) (io.ReadCloser, error) {
	return i.client.ImageFile(ctx, i.claim, digest)
}

// prepare is a named worker's preparation of the instance, into the cache.
func (f *images) prepare(t *testing.T, cache string, pulled func()) error {
	t.Helper()

	return f.prepareFrom(t, cache, instanceImage{client: f.client, claim: f.claim, pulled: pulled})
}

// prepareFrom is prepare with the image from server. Nil reads the cache alone, as the boot
// does.
func (f *images) prepareFrom(t *testing.T, cache string, server workloads.InstanceImage) error {
	t.Helper()

	needs, err := f.client.Preparation(t.Context(), f.claim)
	check(t, err)

	archive := filepath.Join(t.TempDir(), "vm-"+runtime.GOARCH+".tar")
	check(t, os.WriteFile(archive, vmimagetest.Tar(t, vmimagetest.VMFiles(runtime.GOARCH)), 0o600))

	var provider vmprovider.Provider

	provider.Assets, provider.State, provider.Cache = blankDisks(t), t.TempDir(), cache
	provider.VMImage, provider.Managed = archive, true

	return provider.Prepare(t.Context(), needs, server, func(int64) {})
}

// blankDisks is a folder with the templates of a workload's writable disks.
func blankDisks(t *testing.T) string {
	t.Helper()

	folder := t.TempDir()
	for _, name := range []string{"scratch", "workspace.ext4", "home.ext4"} {
		check(t, os.WriteFile(filepath.Join(folder, name), nil, 0o600))
	}

	return folder
}

// cached are the digests of the files in a cache, each of which has to match its name.
func cached(t *testing.T, cache string) []string {
	t.Helper()

	entries, err := os.ReadDir(filepath.Join(cache, "blobs"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	check(t, err)

	var digests []string

	for _, entry := range entries {
		data := blob(t, cache, entry.Name())

		if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != entry.Name() {
			t.Errorf("%s has other content", entry.Name())
		}

		digests = append(digests, "sha256:"+entry.Name())
	}

	return digests
}

// blob reads a file of a cache.
func blob(t *testing.T, cache, name string) []byte {
	t.Helper()

	data, err := fs.ReadFile(os.DirFS(cache), "blobs/"+name)
	check(t, err)

	return data
}

func clean(t *testing.T, name, text string) {
	t.Helper()

	for _, word := range secretWords() {
		if strings.Contains(text, word) {
			t.Errorf("%s has %q: %s", name, word, text)
		}
	}
}

// Safety and liveness: the worker gets every file of the image from its server, none from
// the registry, and a second preparation fetches none again. No log or error has the token
// or a signed address.
func TestImageReachesWorker(t *testing.T) {
	t.Parallel()

	fixture := startImages(t)
	cache := t.TempDir()

	check(t, fixture.prepare(t, cache, nil))

	want, got := cached(t, fixture.cache), cached(t, cache)
	if len(want) != 4 || !slices.Equal(got, want) {
		t.Fatalf("the worker has %v, and the server %v", got, want)
	}

	asked := fixture.files.reset("")
	if len(asked) != len(want) {
		t.Errorf("asked for %v", asked)
	}

	// The boot reads the cache alone, and finds the whole image there.
	check(t, fixture.prepareFrom(t, cache, nil))

	if read := fixture.files.reset(""); len(read) != 0 {
		t.Errorf("the boot's read of the cache asked for %v", read)
	}

	check(t, fixture.prepare(t, cache, nil))

	if again := fixture.files.reset(""); len(again) != 0 {
		t.Errorf("a second preparation asked for %v", again)
	}

	// A worker with the server's cache fetches nothing.
	check(t, fixture.prepare(t, fixture.cache, nil))

	if shared := fixture.files.reset(""); len(shared) != 0 {
		t.Errorf("a worker with the server's cache asked for %v", shared)
	}

	clean(t, "the log", fixture.log.String())
}

// refuse sends the refusal of a failed preparation, as the worker does, and returns how the
// instance shows then.
func (f *images) refuse(t *testing.T, cause error) peoplesdk.WorkloadInstance {
	t.Helper()

	failed, ok := errors.AsType[*workloads.ImageError](cause)
	if !ok {
		panic(cause)
	}

	reason := vmprovider.PreparationReason(cause)
	check(t, f.client.Refuse(t.Context(), workloads.Refusal{
		Claim: f.claim, Reason: reason, Message: failed.Reason,
	}))

	return f.viewInstance(t, f.created)
}

// atSignIn fails the registry's sign-in with status.
func atSignIn(status int) func(*http.Request) int {
	return func(request *http.Request) int {
		if request.URL.Path == "/token" {
			return status
		}

		return 0
	}
}

// Liveness: the reason of a failed pull reaches the instance, which waits for another try.
// Safety: the reason never has the token.
func TestImageFailureShows(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		grant  error
		fail   func(*http.Request) int
		reason string
		words  string
	}{
		// Each cause starts after the server has taken the workload.
		"no token": {
			secrets.ErrNoImageToken, nil,
			tokenMissing, storeToken,
		},
		// The stand-in's answer to a refusal quotes the credentials and the address.
		"refused": {nil, atSignIn(http.StatusForbidden), tokenRefused, "refuses"},
		"registry down": {
			nil, atSignIn(http.StatusNotImplemented),
			pullFailed, "download of the image failed",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fixture := startImages(t)
			fixture.grants.Fail(test.grant)
			fixture.site.Fail = test.fail
			cache := t.TempDir()

			err := fixture.prepare(t, cache, nil)

			got := fixture.refuse(t, err)
			if got.State != peoplesdk.WorkloadInstanceStateWaiting || got.Refusal == nil ||
				got.Refusal.Reason != test.reason || got.Refusal.Message == nil ||
				!strings.Contains(*got.Refusal.Message, test.words) {
				t.Fatalf("%s: %+v, %+v after %v", name, got, got.Refusal, err)
			}

			clean(t, "the error", err.Error())
			clean(t, "the message", *got.Refusal.Message)
			clean(t, "the log", fixture.log.String())

			if files := cached(t, cache); len(files) != 0 {
				t.Errorf("the worker's cache has %v", files)
			}
		})
	}
}

// Safety: a damaged file and a transfer that breaks off leave nothing under a final name in
// the worker's cache.
func TestImageDamaged(t *testing.T) {
	t.Parallel()

	t.Run("wrong file", func(t *testing.T) {
		t.Parallel()

		fixture := startImages(t)
		damaged := ""
		cache := fixture.damagedPrepare(t, func() {
			if damaged == "" {
				damaged = overwriteLayer(t, fixture.cache)
			}
		})

		if got := cached(t, cache); slices.Contains(got, "sha256:"+damaged) {
			t.Errorf("the damaged file is in the worker's cache: %v", got)
		}
	})

	t.Run("cut transfer", func(t *testing.T) {
		t.Parallel()

		fixture := startImages(t)
		fixture.files.reset(fixture.layer)

		cache := fixture.damagedPrepare(t, nil)

		got := cached(t, cache) // Fails for a file with other content.
		if len(got) != 3 || slices.Contains(got, fixture.layer) {
			t.Errorf("the worker's cache has %v", got)
		}

		// A later try gets the file that's missing, and no other.
		fixture.files.reset("")

		err := fixture.prepare(t, cache, nil)
		if again := fixture.files.reset(""); err != nil ||
			!slices.Equal(again, []string{fixture.layer}) {
			t.Errorf("the next try asked for %v: %v", again, err)
		}
	})
}

// damagedPrepare prepares an instance whose image doesn't arrive as it is, and returns the
// worker's cache.
func (f *images) damagedPrepare(t *testing.T, pulled func()) string {
	t.Helper()

	cache := t.TempDir()
	err := f.prepare(t, cache, pulled)

	failed, ok := errors.AsType[*workloads.ImageError](err)
	if !ok || !errors.Is(err, workloads.ErrImagePull) ||
		failed.Reason != "the transfer from the server was interrupted or damaged" {
		t.Fatalf("preparation: %v", err)
	}

	clean(t, "the log", f.log.String())

	return cache
}

// overwriteLayer puts other content into the layer's file of a cache, and returns its name.
func overwriteLayer(t *testing.T, cache string) string {
	t.Helper()

	name := layerOf(t, cache)
	root, err := os.OpenRoot(filepath.Join(cache, "blobs"))
	check(t, err)

	defer func() { _ = root.Close() }()

	data := blob(t, cache, name)
	check(t, root.Chmod(name, 0o600))
	check(t, root.WriteFile(name, bytes.Repeat([]byte("x"), len(data)), 0o600))

	return name
}

// layerOf is the name of the layer's file in a cache.
func layerOf(t *testing.T, cache string) string {
	t.Helper()

	entries, err := os.ReadDir(filepath.Join(cache, "blobs"))
	check(t, err)

	for _, entry := range entries {
		if bytes.HasPrefix(blob(t, cache, entry.Name()), []byte("the layer of ")) {
			return entry.Name()
		}
	}

	t.Fatal("no layer in the server's cache")

	return ""
}

// answer is what the server says to a request for the image or a file of it.
func (f *images) answer(t *testing.T, claim workloads.Claim, digest string) string {
	t.Helper()

	previous := f.caller.Swap(&claim.WorkerID)
	defer f.caller.Store(previous)

	params := worker.GetInstanceImageFileParams{
		Run: int(claim.Run), Reservation: int(claim.Reservation),
	}

	var err error

	if digest == "" {
		_, err = f.worker.PullInstanceImageWithResponse(t.Context(), claim.InstanceID,
			worker.InstanceImageRequest{
				Run: params.Run, Reservation: params.Reservation,
				Architecture: worker.InstanceImageRequestArchitecture(runtime.GOARCH),
			})
	} else {
		var response *http.Response

		response, err = f.worker.GetInstanceImageFile(
			t.Context(),
			claim.InstanceID,
			digest,
			&params,
		)
		if err == nil {
			_ = response.Body.Close()
		}
	}

	refused := code(err)
	if err == nil || refused == "" {
		t.Fatalf("no refusal: %v", err)
	}

	clean(t, "the answer", err.Error())

	return refused + " " + err.Error()
}

// Safety: only a worker that holds the instance gets its image, and only the files that the
// image of that instance names. Every other sender and file gets the answer of an unknown one.
func TestImageRefusesOthers(t *testing.T) {
	t.Parallel()

	fixture := startImages(t)
	own := fixture.image[strings.Index(fixture.image, "@")+1:]
	unknown := "sha256:" + strings.Repeat("0", 64)

	// Before a pull, the server lists no file.
	want := fixture.answer(t, fixture.claim, unknown)
	if got := fixture.answer(t, fixture.claim, own); got != want {
		t.Errorf("before a pull: %s", got)
	}

	err := fixture.prepare(t, t.TempDir(), nil)
	parts := cached(t, fixture.cache)

	if err != nil || len(parts) == 0 {
		t.Fatalf("no pull: %v", err)
	}

	other := []byte("a file of another image")
	sum := sha256.Sum256(other)
	name := hex.EncodeToString(sum[:])
	check(t, os.WriteFile(filepath.Join(fixture.cache, "blobs", name), other, 0o600))

	another, stale, moved := fixture.claim, fixture.claim, fixture.claim
	another.WorkerID = fixture.other
	stale.Run++
	moved.Reservation++

	for sender, claim := range map[string]workloads.Claim{
		"another worker": another, "another run": stale, "another reservation": moved,
	} {
		if got := fixture.answer(t, claim, own); got != want {
			t.Errorf("a file for %s: %s", sender, got)
		}

		if got := fixture.answer(t, claim, ""); !strings.HasPrefix(got, "NotFound ") {
			t.Errorf("a pull for %s: %s", sender, got)
		}
	}

	if got := fixture.answer(t, fixture.claim, "sha256:"+name); got != want {
		t.Errorf("a file of another image: %s", got)
	}

	fixture.refusesLater(t, own, want)
}

// refusesLater expects the answer want for the file once the instance has ended, and for an
// instance of another image.
func (f *images) refusesLater(t *testing.T, file, want string) {
	t.Helper()

	f.stopInstances(t, f.created)

	if got := f.answer(t, f.claim, file); got != want {
		t.Errorf("a file for an ended instance: %s", got)
	}

	// An instance of another image has no private image, also with its reservation.
	f.image = image
	f.reserve(t)

	if got := f.answer(t, f.claim, file); got != want {
		t.Errorf("a file for an instance of another image: %s", got)
	}

	if got := f.answer(t, f.claim, ""); !strings.HasPrefix(got, "NotFound ") {
		t.Errorf("a pull for an instance of another image: %s", got)
	}

	clean(t, "the log", f.log.String())
}
