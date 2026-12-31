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
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	workerhttp "go.tbhb.dev/afakt/internal/httpapi/worker"
	workloadshttp "go.tbhb.dev/afakt/internal/httpapi/workloads"
	"go.tbhb.dev/afakt/internal/modules/secrets/secretstest"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workerapi"
	"go.tbhb.dev/afakt/internal/platform/testutil/vmimagetest"
	"go.tbhb.dev/afakt/sdk/go/worker"
	peoplesdk "go.tbhb.dev/afakt/sdk/go/workloads"
)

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

	return b.text.Write(data)
}

func (b *buffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.text.String()
}

// fileRoute counts the requests for files, and breaks them off if cut says so.
type fileRoute struct {
	mu    sync.Mutex
	asked []string
	cut   bool
}

func (f *fileRoute) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, digest, file := strings.Cut(request.URL.Path, "/image/files/")

		f.mu.Lock()
		cut := f.cut

		if file {
			f.asked = append(f.asked, digest)
		}

		f.mu.Unlock()

		if !file || !cut {
			next.ServeHTTP(writer, request)

			return
		}

		// Half of the file, and then the connection ends.
		next.ServeHTTP(&half{ResponseWriter: writer}, request)
	})
}

func (f *fileRoute) reset(cut bool) []string {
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
	parts   []string
	client  workerapi.Client
	claim   workloads.Claim
	created *peoplesdk.Workload
}

// startImages starts the server and reserves an instance for the stand-in worker.
func startImages(t *testing.T, withToken bool) *images {
	t.Helper()

	site := vmimagetest.PrivateSite(t, runtime.GOARCH)
	index := site.Registry.Tagged(vmimagetest.PrivateRepo, "latest")
	site.Registry.Sign(t, index, []byte("a signature"))

	grants := secretstest.NewWorkloadGrants()
	if withToken {
		grants.AddImageToken(project, vmimagetest.PrivateToken)
	}

	logged, files, cache := new(buffer), new(fileRoute), t.TempDir()
	log := slog.New(slog.NewTextHandler(logged, nil))
	module, stop := run(t, log, grants, cache, afaktserver.ImageCheck{
		Verify:    func(context.Context, string, [][]byte, string) error { return nil },
		Signature: errors.New("no signature"), Root: errors.New("no root"), Transport: site,
	})

	forWorkers, err := workerhttp.NewHandler(workerhttp.Deps{Workloads: module, Log: log})
	if err != nil {
		panic(err)
	}

	forPeople, err := workloadshttp.New(workloadshttp.Deps{Workloads: module, Log: log})
	if err != nil {
		panic(err)
	}

	linkMux, wrapped, apiMux := http.NewServeMux(), http.NewServeMux(), http.NewServeMux()
	forWorkers.RegisterHTTP(linkMux)
	forPeople.RegisterHTTP(apiMux)
	wrapped.Handle(workerhttp.ImageFileRoute, files.wrap(linkMux))
	wrapped.Handle("/", linkMux)

	link := serve(t, log, wrapped, "link.sock", workerhttp.ImageFileRoute)
	srv := connect(t, link, serve(t, log, apiMux, "afakt.sock"))
	srv.stop = stop

	fixture := &images{
		server: srv, site: site, grants: grants, log: logged, files: files, cache: cache,
		image:  workloads.PrivateImage + "@" + index.Digest.String(),
		parts:  nil,
		client: workerapi.New(srv.worker), claim: workloads.Claim{}, created: nil,
	}
	fixture.reserve(t)

	return fixture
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
		InstanceID: f.created.FirstInstanceID, WorkerID: workerID, Run: 1,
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

// prepare is a named worker's preparation of the instance, into the cache. It fails at the
// image's disk at the latest, because the stand-in's layer is no archive.
func (f *images) prepare(t *testing.T, cache string, pulled func()) error {
	t.Helper()

	needs, err := f.client.Preparation(t.Context(), f.claim)
	check(t, err)

	vm := filepath.Join(t.TempDir(), "vm-"+runtime.GOARCH+".tar")
	check(t, os.WriteFile(vm, vmimagetest.Tar(t, vmimagetest.VMFiles(runtime.GOARCH)), 0o600))

	var provider vmprovider.Provider

	provider.Assets, provider.State, provider.Cache = t.TempDir(), t.TempDir(), cache
	provider.VMImage, provider.Managed = vm, true

	return provider.Prepare(t.Context(), needs,
		instanceImage{client: f.client, claim: f.claim, pulled: pulled}, func(int64) {})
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
		data, err := os.ReadFile(filepath.Join(cache, "blobs", entry.Name()))
		check(t, err)

		if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != entry.Name() {
			t.Errorf("%s has other content", entry.Name())
		}

		digests = append(digests, "sha256:"+entry.Name())
	}

	return digests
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

	fixture := startImages(t, true)
	cache := t.TempDir()

	err := fixture.prepare(t, cache, nil)

	var failed *workloads.ImageError

	if errors.As(err, &failed) {
		t.Fatalf("preparation: %v", err)
	}

	want, got := cached(t, fixture.cache), cached(t, cache)
	if len(want) != 4 || !slices.Equal(got, want) {
		t.Fatalf("the worker has %v, and the server %v: %v", got, want, err)
	}

	asked := fixture.files.reset(false)
	if len(asked) != len(want) {
		t.Errorf("asked for %v", asked)
	}

	err = fixture.prepare(t, cache, nil)
	if again := fixture.files.reset(false); len(again) != 0 {
		t.Errorf("a second preparation asked for %v: %v", again, err)
	}

	// A worker with the server's cache fetches nothing.
	err = fixture.prepare(t, fixture.cache, nil)
	if shared := fixture.files.reset(false); len(shared) != 0 {
		t.Errorf("a worker with the server's cache asked for %v: %v", shared, err)
	}

	clean(t, "the log", fixture.log.String())
}

// refuse sends the refusal of a failed preparation, as the worker does, and returns how the
// instance shows then.
func (f *images) refuse(t *testing.T, cause error) peoplesdk.WorkloadInstance {
	t.Helper()

	var failed *workloads.ImageError

	if !errors.As(cause, &failed) {
		t.Fatalf("no image error: %v", cause)

		return peoplesdk.WorkloadInstance{}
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
		token  bool
		fail   func(*http.Request) int
		reason string
		words  string
	}{
		"no token": {false, nil, "ImageTokenMissing", "secret create github-packages-token"},
		// The stand-in's answer to a refusal quotes the credentials and the address.
		"refused":       {true, atSignIn(http.StatusForbidden), "ImageTokenRefused", "refuses"},
		"registry down": {
			true, atSignIn(http.StatusNotImplemented),
			"ImagePullFailed", "download of the image failed",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fixture := startImages(t, test.token)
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
// the worker's cache. A later try gets the whole image.
func TestImageDamaged(t *testing.T) {
	t.Parallel()

	for _, fault := range []string{"wrong file", "cut transfer"} {
		t.Run(fault, func(t *testing.T) {
			t.Parallel()

			fixture := startImages(t, true)
			cache := t.TempDir()

			var damaged string

			damage := func() {
				if damaged != "" {
					return
				}

				damaged = layerOf(t, fixture.cache)
				data, err := os.ReadFile(damaged)
				check(t, err)
				check(t, os.Chmod(damaged, 0o600))
				check(t, os.WriteFile(damaged, bytes.Repeat([]byte("x"), len(data)), 0o600))
			}

			if fault == "cut transfer" {
				fixture.files.reset(true)

				damage = nil
			}

			err := fixture.prepare(t, cache, damage)

			var failed *workloads.ImageError

			if !errors.As(err, &failed) || !errors.Is(err, workloads.ErrImagePull) ||
				failed.Reason != "the transfer from the server was interrupted or damaged" {
				t.Fatalf("%s: %v", fault, err)
			}

			got := cached(t, cache) // Fails for a file with other content.
			if damaged != "" && slices.Contains(got, "sha256:"+filepath.Base(damaged)) {
				t.Errorf("the damaged file is in the worker's cache: %v", got)
			}

			clean(t, "the log", fixture.log.String())
		})
	}
}

// layerOf is the layer's file in a cache.
func layerOf(t *testing.T, cache string) string {
	t.Helper()

	entries, err := os.ReadDir(filepath.Join(cache, "blobs"))
	check(t, err)

	for _, entry := range entries {
		name := filepath.Join(cache, "blobs", entry.Name())
		data, err := os.ReadFile(name)
		check(t, err)

		if bytes.HasPrefix(data, []byte("the layer of ")) {
			return name
		}
	}

	t.Fatal("no layer in the server's cache")

	return ""
}

// answer is what the server says to a request for the image or a file of it.
func (f *images) answer(t *testing.T, claim workloads.Claim, digest string) string {
	t.Helper()

	params := worker.GetInstanceImageFileParams{
		Id: claim.WorkerID, Run: int(claim.Run), Reservation: int(claim.Reservation),
	}

	var err error

	if digest == "" {
		_, err = f.worker.PullInstanceImageWithResponse(t.Context(), claim.InstanceID,
			worker.InstanceImageRequest{
				Id: claim.WorkerID, Run: params.Run, Reservation: params.Reservation,
				Architecture: worker.InstanceImageRequestArchitecture(runtime.GOARCH),
			})
	} else {
		_, err = f.worker.GetInstanceImageFile(t.Context(), claim.InstanceID, digest, &params)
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

	fixture := startImages(t, true)
	own := fixture.image[strings.Index(fixture.image, "@")+1:]
	unknown := "sha256:" + strings.Repeat("0", 64)

	// Before a pull, the server lists no file.
	want := fixture.answer(t, fixture.claim, unknown)
	if got := fixture.answer(t, fixture.claim, own); got != want {
		t.Errorf("before a pull: %s", got)
	}

	err := fixture.prepare(t, t.TempDir(), nil)
	parts := cached(t, fixture.cache)

	if len(parts) == 0 {
		t.Fatalf("no pull: %v", err)
	}

	other := []byte("a file of another image")
	sum := sha256.Sum256(other)
	name := hex.EncodeToString(sum[:])
	check(t, os.WriteFile(filepath.Join(fixture.cache, "blobs", name), other, 0o600))

	another, stale, moved := fixture.claim, fixture.claim, fixture.claim
	another.WorkerID = "worker_01kc000000e008000000000005"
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

	fixture.stopInstances(t, fixture.created)

	if got := fixture.answer(t, fixture.claim, own); got != want {
		t.Errorf("a file for an ended instance: %s", got)
	}

	// An instance of another image has no private image, also with its reservation.
	fixture.image = image
	fixture.reserve(t)

	if got := fixture.answer(t, fixture.claim, own); got != want {
		t.Errorf("a file for an instance of another image: %s", got)
	}

	clean(t, "the log", fixture.log.String())
}
