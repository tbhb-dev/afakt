// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Exercise the private supervisor launch record.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"oras.land/oras-go/v2/errdef"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"go.tbhb.dev/afakt/internal/adapter/outbound/imagecache"
	"go.tbhb.dev/afakt/internal/adapter/outbound/imagedisk"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage/vmimagetest"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/errs"
)

const (
	fixtureImage = "fixture"
	ubuntuImage  = "ubuntu"
	vmRepository = "test/vm"
)

// checkUses wants the VM image's manifest and layer named, for the cache's cleanup.
func checkUses(t *testing.T, cache, assets string) {
	t.Helper()

	//nolint:gosec // The test's own folder.
	uses, err := os.ReadFile(filepath.Join(assets, imagecache.UsesFile))
	if err != nil || len(strings.Fields(string(uses))) != 2 {
		t.Fatalf("uses: %q, %v", uses, err)
	}

	for name := range strings.FieldsSeq(string(uses)) {
		_, err = os.Stat(filepath.Join(cache, filepath.Clean(name)))
		if err != nil {
			t.Fatal(err)
		}
	}
}

// fixtureRegistry is a registry inside the test with an assets folder that uses
// it.
type fixtureRegistry struct {
	*vmimagetest.Registry

	assets, cache string
	from          source
}

func newFixtureRegistry(t *testing.T) *fixtureRegistry {
	t.Helper()

	var reg fixtureRegistry

	reg.Registry, reg.assets = vmimagetest.New(t), filepath.Join(t.TempDir(), "assets")
	reg.from.prefix = reg.Host() + "/test/afakt"
	reg.from.fetcher.Transport = reg.Transport()
	reg.cache = filepath.Join(t.TempDir(), "cache")

	for _, path := range []string{"workspaces", "oci/blobs"} {
		err := os.MkdirAll(filepath.Join(reg.assets, path), privateDir)
		if err != nil {
			t.Fatal(err)
		}
	}

	for _, name := range []string{scratchDisk, "workspace.ext4"} {
		err := os.WriteFile(filepath.Join(reg.assets, name), nil, privateFile)
		if err != nil {
			t.Fatal(err)
		}
	}

	reg.publish(t, runtime.GOARCH)
	writeImageLayout(t, filepath.Join(reg.assets, "oci"))

	return &reg
}

// writeImageLayout fills dir with the smallest image that becomes a disk: one
// layer, a tar archive without entries.
func writeImageLayout(t *testing.T, dir string) {
	t.Helper()

	put := func(name string, data []byte) string {
		sum := sha256.Sum256(data)
		if name == "" {
			name = filepath.Join("blobs", "sha256", hex.EncodeToString(sum[:]))
		}

		err := os.WriteFile(filepath.Join(dir, name), data, privateFile)
		if err != nil {
			t.Fatal(err)
		}

		return fmt.Sprintf(`"digest":"sha256:%x","size":%d`, sum, len(data))
	}

	err := os.MkdirAll(filepath.Join(dir, "blobs", "sha256"), privateDir)
	if err != nil {
		t.Fatal(err)
	}

	layer := make([]byte, 1024)
	blob := put("", layer)
	config := put("", fmt.Appendf(nil,
		`{"os":"linux","architecture":%q,"rootfs":{"type":"layers","diff_ids":["sha256:%x"]}}`,
		runtime.GOARCH, sha256.Sum256(layer)))
	manifest := put("", fmt.Appendf(nil, `{"config":{%s},"layers":[{`+
		`"mediaType":"application/vnd.oci.image.layer.v1.tar",%s}]}`, config, blob))
	put("index.json", fmt.Appendf(nil, `{"manifests":[{`+
		`"mediaType":"application/vnd.oci.image.manifest.v1+json",%s}]}`, manifest))
}

// publish pins a VM archive that claims to be built for arch.
func (reg *fixtureRegistry) publish(t *testing.T, arch string) {
	t.Helper()

	manifest, _ := reg.Archive(t, vmRepository, vmimagetest.Tar(t, vmimagetest.VMFiles(arch)))
	reg.from.vm = reg.Host() + "/" + vmRepository + "@" + manifest.Digest.String()
}

func (reg *fixtureRegistry) plan() boot {
	var plan boot

	plan.Managed = true
	plan.Assets, plan.Cache = reg.assets, reg.cache
	plan.Spec.ImageRef = fixtureImage

	return plan
}

// The built-in images come from the registry once, then from the cache.
func TestPrepareBuiltInImage(t *testing.T) {
	t.Parallel()

	reg := newFixtureRegistry(t)
	manifest, layer := reg.Image(t, "test/afakt-base-ubuntu", runtime.GOARCH)
	plan := reg.plan()
	plan.Spec.ImageRef = ubuntuImage

	for range 2 {
		workload := t.TempDir()

		err := prepareAssets(t.Context(), workload, plan, reg.from)
		if err != nil {
			t.Fatal(err)
		}

		ready, err := plan.finished(workload)
		if err != nil || ready.Spec.ImageRef != ubuntuImage+"@"+manifest.Digest.String() {
			t.Fatalf("image: %q, %v", ready.Spec.ImageRef, err)
		}

		checkUses(t, plan.Cache, ready.Assets)

		_, err = os.Stat(filepath.Join(ready.Assets, "oci/blobs/sha256", layer.Digest.Encoded()))
		index, indexErr := os.ReadFile(filepath.Join(ready.Assets, "oci/index.json"))

		if errors.Join(err, indexErr) != nil ||
			!strings.Contains(string(index), manifest.Digest.String()) {
			t.Fatal(err, indexErr, string(index))
		}

		got, err := os.ReadFile(filepath.Join(ready.Assets, vmImageFile))
		if string(got) != reg.from.vm {
			t.Fatalf("VM image record: %q, %v", got, err)
		}
	}

	// The VM manifest and archive, then the index, manifest, config and layer.
	if got := reg.Downloads(); len(got) != 6 {
		t.Fatalf("downloads: %v", got)
	}
}

// An installed afakt boots its own VM image, whatever is published later.
func TestNewerImageIgnored(t *testing.T) {
	t.Parallel()

	reg := newFixtureRegistry(t)
	files := vmimagetest.VMFiles(runtime.GOARCH)
	files[2].Data = "newer kernel"
	files[4].Data = vmimagetest.Sums(files[:4])
	reg.Archive(t, vmRepository, vmimagetest.Tar(t, files)) // This moves latest.

	dir := t.TempDir()

	err := prepareAssets(t.Context(), dir, reg.plan(), reg.from)
	if err != nil {
		t.Fatal(err)
	}

	//nolint:gosec // Inside the test directory.
	kernel, err := os.ReadFile(filepath.Join(dir, bootDir, "kernel"))
	//nolint:gosec // Inside the test directory.
	record, recordErr := os.ReadFile(filepath.Join(dir, bootDir, vmImageFile))

	if errors.Join(err, recordErr) != nil || string(kernel) != "kernel image" ||
		string(record) != reg.from.vm {
		t.Fatalf("kernel %q, record %q, %v, %v", kernel, record, err, recordErr)
	}
}

// emptyRegistry has no image, and records what it's asked for.
type emptyRegistry struct{ asked []string }

func (reg *emptyRegistry) RoundTrip(req *http.Request) (*http.Response, error) {
	reg.asked = append(reg.asked, req.URL.Host+req.URL.Path)
	answer := httptest.NewRecorder()
	http.NotFound(answer, req)

	response := answer.Result()
	response.Request = req

	return response, nil
}

// Without a test's own image, afakt asks for the pinned one and nothing else.
// When that's gone, a person learns what to do.
func TestPinnedImageGone(t *testing.T) {
	t.Parallel()

	pin, err := vmimage.Pinned(runtime.GOARCH)
	if err != nil {
		t.Fatal(err)
	}

	var (
		reg  emptyRegistry
		from source
	)

	from.fetcher.Transport = &reg

	const missing = "the registry no longer has the VM image that this afakt boots, "

	err = prepareAssets(t.Context(), t.TempDir(), newFixtureRegistry(t).plan(), from)
	if err == nil || !errors.Is(err, errdef.ErrNotFound) ||
		!strings.HasPrefix(err.Error(), missing+pin+": install a newer afakt: ") {
		t.Fatal(err)
	}

	host, path, _ := strings.Cut(pin, "/")
	want := host + "/v2/" + strings.Replace(path, "@", "/manifests/", 1)

	if !slices.Equal(reg.asked, []string{want}) {
		t.Fatalf("asked for %v, want %s", reg.asked, want)
	}
}

// A newer afakt doesn't bring back a container image.
func TestContainerImageGone(t *testing.T) {
	t.Parallel()

	reg := newFixtureRegistry(t)
	plan := reg.plan()
	plan.Spec.ImageRef = "ubuntu"

	err := prepareAssets(t.Context(), t.TempDir(), plan, reg.from)
	if err == nil || !errors.Is(err, errdef.ErrNotFound) ||
		strings.Contains(err.Error(), "newer afakt") {
		t.Fatal(err)
	}
}

func TestHalfWrittenFolder(t *testing.T) {
	t.Parallel()

	reg := newFixtureRegistry(t)
	plan := reg.plan()
	workload := t.TempDir()

	// A failed preparation leaves neither a final folder nor a partial one.
	reg.publish(t, "other")

	err := prepareAssets(t.Context(), workload, plan, reg.from)
	if err == nil || !strings.Contains(err.Error(), "failed verification") {
		t.Fatalf("failed fetch accepted: %v", err)
	}

	checkNoFolder(t, workload)

	// A dead caller's partial folder is never what the supervisor reads.
	err = os.Mkdir(filepath.Join(workload, bootDir+"-dead"), privateDir)
	if err != nil {
		t.Fatal(err)
	}

	_, err = plan.finished(workload)
	if !errors.Is(err, os.ErrNotExist) || !strings.Contains(err.Error(), "not finished") {
		t.Fatalf("partial folder accepted: %v", err)
	}

	reg.publish(t, runtime.GOARCH)

	err = prepareAssets(t.Context(), workload, plan, reg.from)
	if err != nil {
		t.Fatal(err)
	}

	checkMissingFiles(t, plan, workload)

	// The end of the disk counts too.
	err = os.WriteFile(filepath.Join(reg.assets, scratchDisk),
		append(make([]byte, 3<<20), 'x'), privateFile)
	if err != nil {
		t.Fatal(err)
	}

	_, err = plan.finished(workload)
	if !errors.Is(err, errUsed) || !strings.Contains(err.Error(), "assets/"+scratchDisk) {
		t.Fatalf("used scratch disk accepted: %v", err)
	}
}

// Neither registry question gets an answer until both have arrived.
func TestFetchTogether(t *testing.T) {
	t.Parallel()

	reg := newFixtureRegistry(t)
	reg.Image(t, "test/afakt-base-ubuntu", runtime.GOARCH)

	var asked sync.WaitGroup

	asked.Add(2)

	reg.Intercept = func(_ http.ResponseWriter, req *http.Request, _ []byte) bool {
		if req.Method == http.MethodHead {
			asked.Done()
			asked.Wait()
		}

		return false
	}

	plan := reg.plan()
	plan.Spec.ImageRef = ubuntuImage

	var out bytes.Buffer

	reg.from.fetcher.Progress = new(vmimage.Progress)
	reg.from.fetcher.Progress.Out = &out

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	err := prepareAssets(ctx, t.TempDir(), plan, reg.from)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Count(out.String(), "\n") != 1 || !strings.HasSuffix(out.String(), "\n") {
		t.Fatalf("progress isn't one line: %q", out.String())
	}
}

// An error from one image ends the fetch of the other, and is the one reported.
func TestFetchFailsTogether(t *testing.T) {
	t.Parallel()

	const vm, base = vmRepository, "afakt-base-ubuntu"

	for broken, waiting := range map[string]string{vm: base, base: vm} {
		reg := newFixtureRegistry(t)
		reg.Image(t, "test/"+base, runtime.GOARCH)

		started := make(chan struct{})
		reg.Intercept = func(writer http.ResponseWriter, req *http.Request, _ []byte) bool {
			if strings.Contains(req.URL.Path, waiting) {
				close(started)
				<-req.Context().Done()

				return true
			}

			<-started
			http.NotFound(writer, req)

			return true
		}

		plan := reg.plan()
		plan.Spec.ImageRef = ubuntuImage
		dir := t.TempDir()

		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		err := prepareAssets(ctx, dir, plan, reg.from)
		ended := ctx.Err()

		cancel()

		if err == nil || ended != nil || !strings.Contains(err.Error(), broken) ||
			!strings.Contains(err.Error(), "not found") {
			t.Fatalf("%s: %v, %v", broken, err, ended)
		}

		checkNoFolder(t, dir)
	}
}

// The supervisor boots nothing from a folder that lacks a file. A command that the
// guest can't take stops a launch even before that.
func TestSupervisorRefusesIncompleteFolder(t *testing.T) {
	reg := newFixtureRegistry(t)
	plan := reg.plan()
	workload := t.TempDir()

	err := prepareAssets(t.Context(), workload, plan, reg.from)
	if err != nil {
		t.Fatal(err)
	}

	plan.Spec.Command = slices.Repeat([]string{"a"}, 4097)

	err = plan.makeImage(t.Context(), workload)
	if err == nil || !strings.Contains(err.Error(), "the command, with ") {
		t.Fatalf("too many words accepted: %v", err)
	}

	err = os.Remove(filepath.Join(workload, bootDir, "initrd"))
	if err != nil {
		t.Fatal(err)
	}

	t.Chdir(workload)

	_, err = plan.stageImages()
	if err == nil || !strings.Contains(err.Error(), "is missing initrd") {
		t.Fatalf("incomplete folder accepted: %v", err)
	}

	_, err = os.Stat("managed")
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("refused folder left marker: %v", err)
	}
}

func TestConcurrentPrepare(t *testing.T) {
	t.Parallel()

	reg := newFixtureRegistry(t)
	shared := t.TempDir()

	// The same final folder, then separate folders that share one cache.
	for _, workloads := range [][]string{{shared, shared}, {t.TempDir(), t.TempDir()}} {
		prepareTogether(t, reg, workloads)
	}
}

func prepareTogether(t *testing.T, reg *fixtureRegistry, workloads []string) {
	t.Helper()

	plan := reg.plan()
	results := make(chan error, len(workloads))

	for _, workload := range workloads {
		go func() {
			results <- prepareAssets(t.Context(), workload, plan, reg.from)
		}()
	}

	for range workloads {
		err := <-results
		if err != nil {
			t.Fatal(err)
		}
	}

	for _, workload := range workloads {
		_, err := plan.finished(workload)
		if err != nil {
			t.Fatal(err)
		}

		entries, err := os.ReadDir(workload)
		if err != nil || len(entries) != 1 {
			t.Fatalf("leftover folders: %v, %v", entries, err)
		}
	}
}

func checkMissingFiles(t *testing.T, plan boot, workload string) {
	t.Helper()

	for _, name := range []string{"kernel", "initrd", "base", scratchDisk, "workspace.ext4"} {
		path := filepath.Join(workload, bootDir, name)

		err := os.Rename(path, path+".gone")
		if err != nil {
			t.Fatal(err)
		}

		_, err = plan.finished(workload)
		if err == nil || !strings.Contains(err.Error(), "is missing "+name) {
			t.Fatalf("folder without %s: %v", name, err)
		}

		err = os.Rename(path+".gone", path)
		if err != nil {
			t.Fatal(err)
		}
	}
}

func checkNoFolder(t *testing.T, workload string) {
	t.Helper()

	folders, err := filepath.Glob(filepath.Join(workload, bootDir+"*"))
	if err != nil || len(folders) != 0 {
		t.Fatalf("failed preparation left folders: %v, %v", folders, err)
	}
}

// The caller's context ends a fetch at once.
func TestFetchDeadline(t *testing.T) {
	t.Parallel()

	reg := newFixtureRegistry(t)
	reg.Intercept = func(_ http.ResponseWriter, r *http.Request, _ []byte) bool {
		<-r.Context().Done()

		return true
	}

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()

	dir := t.TempDir()
	start := time.Now()

	err := prepareAssets(ctx, dir, reg.plan(), reg.from)
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 5*time.Second {
		t.Fatalf("expected fetch timeout, got %v", err)
	}

	checkNoFolder(t, dir)
}

func TestNormalizeImage(t *testing.T) {
	t.Parallel()

	sum := "sha256:" + strings.Repeat("a", 64)
	for raw, want := range map[string]string{
		"debian":                         "docker.io/library/debian:latest",
		"debian:stable":                  "docker.io/library/debian:stable",
		"myorg/app":                      "docker.io/myorg/app:latest",
		"docker.io/debian":               "docker.io/library/debian:latest",
		"index.docker.io/library/ubuntu": "docker.io/library/ubuntu:latest",
		"ghcr.io/tbhb-dev/app":           "ghcr.io/tbhb-dev/app:latest",
		"localhost:5000/app":             "localhost:5000/app:latest",
		"debian@" + sum:                  "docker.io/library/debian@" + sum,
		"debian:stable@" + sum:           "docker.io/library/debian@" + sum,
	} {
		got, err := NormalizeImage(raw)
		if err != nil || got != want {
			t.Errorf("NormalizeImage(%q) = %q, %v (want %q)", raw, got, err, want)
		}
	}

	for _, bad := range []string{
		"", "debian:stable ", "http://example.com/app:latest",
		"user:hunter2@example.com/app:latest", "docker.io/library/debian@sha256:bad",
	} {
		_, err := NormalizeImage(bad)
		if err == nil || strings.Contains(err.Error(), "hunter2") {
			t.Errorf("NormalizeImage(%q) = %v", bad, err)
		}
	}
}

// Every way to write the private image that reaches its registry has to be seen as
// one, or it would start without the check of who signed it.
func TestNormalizedPrivateImage(t *testing.T) {
	t.Parallel()

	const path = "/tbhb-dev/afakt-workload-agents"

	for raw, want := range map[string]string{
		"ghcr.io" + path:                  "latest",
		"GHCR.io" + path + ":v1":          "v1",
		"ghcr.io:443" + path:              "latest",
		"ghcr.io:8443" + path + ":latest": "",
	} {
		image, err := NormalizeImage(raw)

		got, private := workload.PrivateReference(image)
		if err != nil || got != want || private != (want != "") {
			t.Errorf("%s: %q, %t, %v, want %q", raw, got, private, err, want)
		}
	}
}

func TestPrepareRegistryImageAndOfflineDigest(t *testing.T) {
	t.Parallel()

	reg := newFixtureRegistry(t)
	manifest, _ := reg.Image(t, "custom/debian", runtime.GOARCH)
	tagRef := reg.Host() + "/custom/debian:stable"
	digestRef := reg.Host() + "/custom/debian@" + manifest.Digest.String()
	reg.Tag("custom/debian", "stable", manifest)
	reg.from.pull = func(_ context.Context, reference string) (string, error) {
		t.Errorf("a public image asked the server for %s", reference)

		return "", errors.ErrUnsupported
	}

	for _, ref := range []string{tagRef, digestRef} {
		plan := reg.plan()
		plan.Managed, plan.Spec.ImageRef = false, ref
		dir := t.TempDir()

		err := prepareAssets(t.Context(), dir, plan, reg.from)
		if plan.offline() || err != nil {
			t.Fatalf("%s: offline=%t, %v", ref, plan.offline(), err)
		}

		ready, err := plan.finished(dir)

		want := strings.Split(ref, "@")[0] + "@" + manifest.Digest.String()
		if err != nil || ready.Spec.ImageRef != want {
			t.Fatalf("%s: got %q, %v (want %q)", ref, ready.Spec.ImageRef, err, want)
		}
	}

	var fixture boot

	fixture.Spec.ImageRef = "alpine@sha256:" + strings.Repeat("0", 64)
	if !fixture.offline() {
		t.Fatal("alpine offline fixture not recognized")
	}
}

func TestCheckImageConfig(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		entrypoint, cmd []string
		user, want      string
	}{
		{nil, []string{"bash"}, "", ""},
		{nil, nil, "1000", ""},
		{nil, nil, "1000:1000", ""},
		{[]string{"/app"}, nil, "", "ENTRYPOINT"},
		{nil, nil, "65532", "USER"},
	} {
		var img imagedisk.Image

		img.Entrypoint, img.Cmd, img.User = testCase.entrypoint, testCase.cmd, testCase.user

		err := checkImageConfig(img)
		if testCase.want == "" && err != nil {
			t.Errorf("%+v: %v", testCase, err)
		} else if testCase.want != "" && (err == nil || !errors.Is(err, workload.ErrUnsupported) ||
			!strings.Contains(err.Error(), testCase.want)) {
			t.Errorf("%s: %v", testCase.want, err)
		}
	}
}

// agents is the repository of the test's registry that stands for the private one.
// Nobody signed what's in it.
const agents = "test/agents"

// publishAgents puts an image that runs command, with a real layer, under an index,
// and names it latest.
func (reg *fixtureRegistry) publishAgents(
	t *testing.T, command string,
) (string, string) {
	t.Helper()

	layer := make([]byte, 1024)
	config := reg.Put(ocispec.MediaTypeImageConfig, fmt.Appendf(nil,
		`{"os":"linux","architecture":%q,"config":{"Cmd":[%q]},`+
			`"rootfs":{"type":"layers","diff_ids":["sha256:%x"]}}`,
		runtime.GOARCH, command, sha256.Sum256(layer)))
	manifest := reg.Manifest(t, config, reg.Put(ocispec.MediaTypeImageLayer, layer))
	index := reg.Put(ocispec.MediaTypeImageIndex, fmt.Appendf(nil, `{"schemaVersion":2,"manifests":[`+
		`{"mediaType":%q,"digest":%q,"size":%d,"platform":{"os":"linux","architecture":%q}}]}`,
		manifest.MediaType, manifest.Digest, manifest.Size, runtime.GOARCH))
	reg.Tag(agents, "latest", index)

	return index.Digest.String(), manifest.Digest.String()
}

// serverFills stands in for the server. It puts what reference names into the folder
// cache, and answers with its digest.
func (reg *fixtureRegistry) serverFills(
	t *testing.T, cache string,
) func(context.Context, string) (string, error) {
	t.Helper()

	layout := t.TempDir()

	return func(ctx context.Context, reference string) (string, error) {
		signed := reference
		if !strings.Contains(reference, ":") {
			signed = reg.Tagged(agents, reference).Digest.String()
		}

		fetcher := reg.from.fetcher
		fetcher.Cache, fetcher.Transport = cache, reg.Transport()
		_, err := fetcher.Image(ctx, reg.Host()+"/"+agents+"@"+signed, runtime.GOARCH, layout)

		return signed, errors.Join(err)
	}
}

type roundTrips func(*http.Request) (*http.Response, error)

func (r roundTrips) RoundTrip(req *http.Request) (*http.Response, error) { return r(req) }

// privateRegistry is a fixtureRegistry whose command fails the test if it asks any
// other registry, such as the private image's.
func privateRegistry(t *testing.T) *fixtureRegistry {
	t.Helper()

	reg := newFixtureRegistry(t)
	reg.from.fetcher.Transport = roundTrips(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host != reg.Host() {
			t.Errorf("the command asked %s", req.URL)

			return nil, errors.ErrUnsupported
		}

		return reg.Transport().RoundTrip(req) //nolint:wrapcheck // The registry's own.
	})

	return reg
}

// A start from the private image takes the digest that the server answered with, also
// if the tag moves right afterwards, records the platform's manifest, and makes its
// disk. It asks the server again if the cache has all of it.
func TestPrivateImage(t *testing.T) {
	t.Parallel()

	for _, asked := range []string{"tag", "index", "platform"} {
		t.Run(asked, func(t *testing.T) {
			t.Parallel()

			reg := privateRegistry(t)
			index, manifest := reg.publishAgents(t, "signed")
			signed := reg.Tagged(agents, "latest")
			name, reference := workload.PrivateImage+":latest", "latest"
			ref := name

			switch asked {
			case "index":
				name, reference, ref = workload.PrivateImage, index, workload.PrivateImage+"@"+index
			case "platform":
				name = "ghcr.io:443/tbhb-dev/afakt-workload-agents"
				reference, ref = manifest, name+"@"+manifest
			}

			var got []string

			fills := reg.serverFills(t, reg.cache)
			from := Provider{images: reg.from, PullImage: func(
				ctx context.Context, reference string,
			) (string, error) {
				got = append(got, reference)
				digest, err := fills(ctx, reference)
				// The cache has what the tag names now, too.
				other, _ := reg.publishAgents(t, "moved")
				_, moved := fills(ctx, other)

				return digest, errors.Join(err, moved)
			}}.imageSource()

			for range 2 {
				reg.Tag(agents, "latest", signed)

				plan, dir := reg.plan(), t.TempDir()
				plan.Spec.ImageRef = ref

				err := plan.fillCache(t.Context(), dir, from)
				if err != nil {
					t.Fatal(err)
				}

				ready, err := plan.finished(dir)
				//nolint:gosec // Inside the test directory.
				settings, readErr := os.ReadFile(filepath.Join(dir, imageSettings))

				if errors.Join(err, readErr) != nil || ready.Spec.ImageRef != name+"@"+manifest ||
					!strings.Contains(string(settings), `"signed"`) {
					t.Fatalf("image %s, settings %s, %v, %v", ready.Spec.ImageRef, settings, err, readErr)
				}
			}

			if !slices.Equal(got, []string{reference, reference}) {
				t.Errorf("the server was asked for %q", got)
			}
		})
	}
}

// launchPrivate tries to start a workload from ref, and returns why it failed. It
// checks that nothing is left of it, and that no disk was made.
func launchPrivate(
	ctx context.Context, t *testing.T, reg *fixtureRegistry, ref string,
	pull func(context.Context, string) (string, error),
) error {
	t.Helper()

	var (
		local Provider
		spec  workload.WorkloadSpec
	)

	local.State, local.Assets, local.Cache = t.TempDir(), reg.assets, reg.cache
	local.images, local.PullImage, spec.ImageRef = reg.from, pull, ref

	_, err := local.Launch(ctx, spec)
	left, readErr := os.ReadDir(local.State)
	_, disks := os.Stat(filepath.Join(reg.cache, "images"))

	if err == nil || readErr != nil || len(left) != 0 || !errors.Is(disks, os.ErrNotExist) {
		t.Errorf("%s: %v, left %v, disks: %v, %v", ref, err, left, disks, readErr)
	}

	return err
}

// Without a good answer of the server, the private image doesn't start, even if the
// cache has all of it under another name. The error names the image and keeps its code.
func TestPrivateImageRefused(t *testing.T) {
	t.Parallel()

	reg := privateRegistry(t)
	index, manifest := reg.publishAgents(t, "signed")
	fills := reg.serverFills(t, reg.cache)

	for _, reference := range []string{index, manifest} {
		_, err := fills(t.Context(), reference)
		if err != nil {
			t.Fatal(err)
		}
	}

	for _, ref := range []string{
		workload.PrivateImage + ":latest",
		workload.PrivateImage + "@" + index,
		workload.PrivateImage + "@" + manifest,
	} {
		for _, code := range []string{
			"server-unreachable", "server-timeout", "image-token-missing", "image-token-refused",
			"image-not-found", "image-not-signed", "image-pull-failed",
		} {
			err := launchPrivate(t.Context(), t, reg, ref,
				func(context.Context, string) (string, error) {
					return "", &errs.CodeError{Code: code, Message: "Do this."}
				})

			coded, ok := errors.AsType[*errs.CodeError](err)
			if !ok || coded.Code != code || coded.Message != ref+": Do this." {
				t.Errorf("%s: %v, want %s", ref, err, code)
			}
		}

		err := launchPrivate(t.Context(), t, reg, ref, nil)
		if !errors.Is(err, workload.ErrUnsupported) || !strings.Contains(err.Error(), ref) {
			t.Errorf("%s without a server: %v", ref, err)
		}
	}
}

// After a good answer, the image still has to be whole in the command's own cache. An
// interruption and a disk that fails stay what they are.
func TestPrivateImageCache(t *testing.T) {
	t.Parallel()

	reg := privateRegistry(t)
	index, manifest := reg.publishAgents(t, "signed")
	ref := workload.PrivateImage + "@" + index
	entry := filepath.Join(reg.cache, cachedBlob(manifest))
	fills := reg.serverFills(t, reg.cache)

	_, err := fills(t.Context(), index)
	if err == nil {
		err = errors.Join(os.Chmod(entry, privateFile), os.WriteFile(entry, nil, privateFile))
	}

	if err != nil {
		t.Fatal(err)
	}

	differs := func(pull func(context.Context, string) (string, error)) {
		t.Helper()

		err := launchPrivate(t.Context(), t, reg, ref, pull)

		coded, ok := errors.AsType[*errs.CodeError](err)
		if !ok || coded.Code != "image-cache-differs" || !strings.HasPrefix(coded.Message, ref+": ") ||
			!strings.Contains(coded.Message, reg.cache+". Start afakt server") {
			t.Errorf("another cache: %v", err)
		}
	}
	// The damaged part stays, and then the server fills another folder.
	differs(func(context.Context, string) (string, error) { return index, nil })
	differs(reg.serverFills(t, t.TempDir()))

	ctx, cancel := context.WithCancel(t.Context())
	err = launchPrivate(ctx, t, reg, ref, func(ctx context.Context, _ string) (string, error) {
		cancel()

		return "", ctx.Err()
	})
	_, coded := errors.AsType[*errs.CodeError](err)

	if !errors.Is(err, context.Canceled) || coded {
		t.Errorf("interrupted: %v", err)
	}

	if os.Geteuid() != 0 { // Root reads any file.
		err = launchPrivate(t.Context(), t, reg, ref,
			func(ctx context.Context, reference string) (string, error) {
				digest, err := fills(ctx, reference)

				return digest, errors.Join(err, os.Chmod(entry, 0))
			})
		_, coded = errors.AsType[*errs.CodeError](err)

		if !errors.Is(err, os.ErrPermission) || coded {
			t.Errorf("a disk that fails: %v", err)
		}

		err = os.Chmod(entry, privateFile)
		if err != nil {
			t.Fatal(err)
		}
	}

	// The server replaces a damaged part.
	err = errors.Join(os.Chmod(entry, privateFile), os.WriteFile(entry, nil, privateFile))
	plan := reg.plan()
	plan.Spec.ImageRef = ref
	from := reg.from
	from.pull = fills

	err = errors.Join(err, plan.fillCache(t.Context(), t.TempDir(), from))
	if err != nil {
		t.Fatal(err)
	}
}
