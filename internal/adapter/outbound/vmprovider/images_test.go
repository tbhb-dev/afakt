// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Exercise the private supervisor launch record.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"oras.land/oras-go/v2/errdef"
	"pgregory.net/rapid"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"go.tbhb.dev/afakt/internal/adapter/outbound/imagecache"
	"go.tbhb.dev/afakt/internal/adapter/outbound/imagedisk"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage/vmimagetest"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/errs"
)

const (
	fixtureImage = "alpine"
	ubuntuImage  = "ubuntu"
	vmRepository = "test/vm"
)

func TestBootConnect(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		var plan boot

		var config supervisor.Config

		var modelErr error

		plan.Managed = rapid.Bool().Draw(run, "managed")

		plan.Spec.Egress = rapid.SampledFrom([]workload.EgressMode{
			"", workload.EgressDenied, workload.EgressOpen, workload.EgressPolicy,
		}).Draw(run, "egress")

		calls, want := "", ""

		if !plan.Managed && plan.Spec.Egress == "" {
			want = "local "
		}

		if rapid.Bool().Draw(run, "profile") {
			plan.Model = new(Model)
			want += "model "

			if rapid.Bool().Draw(run, "broken model") {
				modelErr = os.ErrNotExist
			} else {
				want += "ended"
			}
		}

		plan.Spec.AllowPrivate = []netip.AddrPort{netip.MustParseAddrPort("10.0.0.5:5432")}

		var gotAllowed []netip.AddrPort

		end, err := plan.connect(Connect{
			Local: func(_ *supervisor.Config, allowed ...netip.AddrPort) {
				calls += "local "
				gotAllowed = allowed
			},
			Model: func(string, Model, *supervisor.Config) (func(), error) {
				calls += "model "

				return func() { calls += "ended" }, modelErr
			},
		}, &config)
		if err == nil {
			end()
		}

		if calls != want || !errors.Is(err, modelErr) ||
			(strings.Contains(want, "local") && !slices.Equal(gotAllowed, plan.Spec.AllowPrivate)) {
			run.Fatalf("callbacks %q, want %q, allowed %v, error %v",
				calls, want, gotAllowed, err)
		}
	})
}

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

	err := os.MkdirAll(filepath.Join(reg.assets, "workspaces"), privateDir)
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{scratchDisk, "workspace.ext4"} {
		err := os.WriteFile(filepath.Join(reg.assets, name), nil, privateFile)
		if err != nil {
			t.Fatal(err)
		}
	}

	reg.publish(t, runtime.GOARCH)
	layer := reg.Put("application/vnd.oci.image.layer.v1.tar", vmimagetest.Tar(t, nil))
	config := reg.Put("application/vnd.oci.image.config.v1+json", fmt.Appendf(nil,
		`{"os":"linux","architecture":%q,"rootfs":{"type":"layers","diff_ids":[%q]}}`,
		runtime.GOARCH, layer.Digest))
	reg.Tag("test/afakt-base-alpine", "latest", reg.Manifest(t, config, layer))

	return &reg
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
		reg     emptyRegistry
		fetcher vmimage.Fetcher
	)

	fetcher.Cache, fetcher.Transport = t.TempDir(), &reg

	const missing = "the registry no longer has the VM image that this afakt boots, "

	err = fetchVM(t.Context(), t.TempDir(), "", fetcher)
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

func TestInvalidImageDoesNotUseLocalLayout(t *testing.T) {
	t.Parallel()

	reg := newFixtureRegistry(t)
	plan := reg.plan()
	plan.Spec.ImageRef = "fixture"
	dir := t.TempDir()

	err := os.Mkdir(filepath.Join(reg.assets, "oci"), privateDir)
	if err != nil {
		t.Fatal(err)
	}

	err = prepareAssets(t.Context(), dir, plan, reg.from)
	if !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("invalid image accepted: %v", err)
	}

	checkNoFolder(t, dir)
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

	reg.SetIntercept(func(_ http.ResponseWriter, req *http.Request, _ []byte) bool {
		if req.Method == http.MethodHead {
			asked.Done()
			asked.Wait()
		}

		return false
	})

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

		reg.SetIntercept(func(writer http.ResponseWriter, req *http.Request, _ []byte) bool {
			if strings.Contains(req.URL.Path, waiting) {
				close(started)
				<-req.Context().Done()

				return true
			}

			<-started
			http.NotFound(writer, req)

			return true
		})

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

	assets := filepath.Join(workload, bootDir)
	for _, name := range []string{scratchDisk, workspaceDisk, "workspaces"} {
		_, err := os.Lstat(filepath.Join(assets, name))
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("boot folder contains %s: %v", name, err)
		}
	}

	for _, file := range []struct{ folder, name string }{
		{assets, "kernel"},
		{assets, "initrd"},
		{assets, baseDisk},
		{plan.Assets, scratchDisk},
		{plan.Assets, workspaceDisk},
	} {
		path := filepath.Join(file.folder, file.name)

		err := os.Rename(path, path+".gone")
		if err != nil {
			t.Fatal(err)
		}

		_, err = plan.finished(workload)
		if err == nil || !strings.Contains(err.Error(), "is missing "+file.name) {
			t.Fatalf("folder without %s: %v", file.name, err)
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
	reg.SetIntercept(func(_ http.ResponseWriter, r *http.Request, _ []byte) bool {
		<-r.Context().Done()

		return true
	})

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
	newer, _ := reg.Image(t, "custom/debian", runtime.GOARCH)
	tagRef := reg.Host() + "/custom/debian:stable"
	digestRef := reg.Host() + "/custom/debian@" + manifest.Digest.String()
<<<<<<< HEAD
	reg.Tag("custom/debian", "stable", newer)
	reg.Tag("custom/debian", "latest", newer)
=======
	reg.Tag("custom/debian", "stable", manifest)
	reg.from.pull = func(_ context.Context, reference string) (string, error) {
		t.Errorf("a public image asked the server for %s", reference)

		return "", errors.ErrUnsupported
	}
>>>>>>> 1467e0d5785e04153b780c8c022c7f2721b09fd3

	for ref, digest := range map[string]string{
		tagRef: newer.Digest.String(), digestRef: manifest.Digest.String(),
	} {
		plan := reg.plan()
		plan.Managed, plan.Spec.ImageRef = false, ref
		dir := t.TempDir()

		err := prepareAssets(t.Context(), dir, plan, reg.from)
		if plan.offline() || err != nil {
			t.Fatalf("%s: offline=%t, %v", ref, plan.offline(), err)
		}

		ready, err := plan.finished(dir)

		want := strings.Split(ref, "@")[0] + "@" + digest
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

	const app, refused = "/app", "USER"

	for _, testCase := range []struct {
		entrypoint, cmd []string
		user, want      string
	}{
		{nil, []string{"bash"}, "", ""},
		{nil, nil, "1000", ""},
		{nil, nil, runUser, ""},
		{[]string{app}, nil, "", ""},
		{[]string{app, "-v"}, []string{"x"}, "1000", ""},
		{nil, nil, "root", ""},
		{nil, nil, "0", ""},
		{nil, nil, "root:root", ""},
		{nil, nil, "0:0", ""},
		{nil, nil, "65532", refused},
		{nil, nil, "node", refused},
		{[]string{app}, nil, "1000:0", refused},
		{nil, nil, "0:1000", refused},
		{nil, nil, "root:0", refused},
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

<<<<<<< HEAD
// Safety: only run asks for the image's own command, and it never holds the
// container open. Without a command to run, it's refused.
func TestImageCommand(t *testing.T) {
	t.Parallel()

	entry, cmd, words := []string{"/entry"}, []string{"serve"}, []string{"word"}

	for _, test := range []struct {
		entrypoint, cmd, given []string
		imageCommand           bool
		want                   []string // Nil holds the container open.
		err                    error
	}{
		{nil, cmd, nil, true, cmd, nil},
		{entry, cmd, nil, true, slices.Concat(entry, cmd), nil},
		{entry, nil, nil, true, entry, nil},
		{nil, nil, nil, true, nil, errNoImageCommand},
		{entry, cmd, nil, false, nil, nil},
		{nil, cmd, nil, false, nil, nil},
		{entry, cmd, words, false, slices.Concat(entry, words), nil},
		{entry, cmd, words, true, slices.Concat(entry, words), nil},
	} {
		var (
			img  imagedisk.Image
			spec workload.WorkloadSpec
			args []string
		)

		img.Entrypoint, img.Cmd = test.entrypoint, test.cmd
		spec.Command, spec.ImageCommand = test.given, test.imageCommand

		create, err := containerCreate(img, spec)
		if create.Args != nil {
			args = *create.Args
		}

		if !errors.Is(err, test.err) || !slices.Equal(args, test.want) ||
			create.Hold != (test.want == nil && test.err == nil) {
			t.Errorf("%+v: args %q, hold %t, %v", test, args, create.Hold, err)
=======
// agents is the repository of the test's registry that stands for the private one.
// Nobody signed what's in it.
const agents = "test/agents"

// publishAgents puts an image that runs command, with a real layer, under an index,
// names it latest, and returns the digests of the index and of the manifest.
func (reg *fixtureRegistry) publishAgents(t *testing.T, command string) (string, string) {
	t.Helper()

	layer := make([]byte, 1024)
	config := reg.Put(ocispec.MediaTypeImageConfig, fmt.Appendf(nil,
		`{"os":"linux","architecture":%q,"config":{"Cmd":[%q]},`+
			`"rootfs":{"type":"layers","diff_ids":["sha256:%x"]}}`,
		runtime.GOARCH, command, sha256.Sum256(layer)))
	manifest := reg.Manifest(t, config, reg.Put(ocispec.MediaTypeImageLayer, layer))
	list := fmt.Appendf(nil, `{"schemaVersion":2,"manifests":[`+
		`{"mediaType":%q,"digest":%q,"size":%d,"platform":{"os":"linux","architecture":%q}}]}`,
		manifest.MediaType, manifest.Digest, manifest.Size, runtime.GOARCH)
	index := reg.Put(ocispec.MediaTypeImageIndex, list)
	reg.Tag(agents, "latest", index)

	return index.Digest.String(), manifest.Digest.String()
}

// serverFills stands in for the server. It puts what reference names into the folder
// cache, and answers with its digest.
func (reg *fixtureRegistry) serverFills(
	t *testing.T, cache string,
) func(context.Context, string) (string, error) {
	return func(ctx context.Context, reference string) (string, error) {
		if !strings.Contains(reference, ":") {
			reference = reg.Tagged(agents, reference).Digest.String()
		}

		fetcher := reg.from.fetcher
		fetcher.Cache, fetcher.Transport = cache, reg.Transport()
		image := reg.Host() + "/" + agents + "@" + reference
		_, err := fetcher.Image(ctx, image, runtime.GOARCH, t.TempDir())

		return reference, errors.Join(err)
	}
}

// A start from the private image takes the digest that the server answered with, also
// if the tag moves right afterwards, records the platform's manifest, and makes its
// disk. It asks the server each time, and a damaged part that the server replaces is
// whole again.
func TestPrivateImage(t *testing.T) {
	t.Parallel()

	reg := newFixtureRegistry(t)
	index, manifest := reg.publishAgents(t, "signed")
	signed := reg.Tagged(agents, "latest")
	fills := reg.serverFills(t, reg.cache)
	entry := filepath.Join(reg.cache, cachedBlob(manifest))

	var got string

	local := Provider{images: reg.from, PullImage: func(
		ctx context.Context, reference string,
	) (string, error) {
		got = reference
		// A part that's damaged, which the server replaces.
		_, _ = os.Chmod(entry, privateFile), os.WriteFile(entry, nil, privateFile)
		digest, err := fills(ctx, reference)
		// The cache has what the tag names now, too.
		other, _ := reg.publishAgents(t, "moved")
		_, moved := fills(ctx, other)

		return digest, errors.Join(err, moved)
	}}

	for _, test := range []struct{ name, ref, asked string }{
		{workload.PrivateImage + ":latest", "", "latest"},
		{workload.PrivateImage, "@" + index, index},
		{"ghcr.io:443/tbhb-dev/afakt-workload-agents", "@" + manifest, manifest},
	} {
		reg.Tag(agents, "latest", signed)

		plan, dir := reg.plan(), t.TempDir()
		plan.Spec.ImageRef = test.name + test.ref

		err := plan.fillCache(t.Context(), dir, local.imageSource())
		ready, finishedErr := plan.finished(dir)

		if errors.Join(err, finishedErr) != nil || got != test.asked ||
			ready.Spec.ImageRef != test.name+"@"+manifest {
			t.Fatalf("asked %q, image %s, %v, %v", got, ready.Spec.ImageRef, err, finishedErr)
>>>>>>> 1467e0d5785e04153b780c8c022c7f2721b09fd3
		}
	}
}

<<<<<<< HEAD
// Safety: run without a command asks for the image's own, so it never waits for a
// held container. create with the same spec holds it.
func TestRunImageCommand(t *testing.T) {
	t.Parallel()

	started := filepath.Join(t.TempDir(), "started")
	provider := standInProvider(t, newFixtureRegistry(t), "touch '"+started+"'")

	var (
		spec   workload.WorkloadSpec
		client Client
	)

	spec.ImageRef, client.Remove = fixtureImage, true

	attached, err := provider.Run(t.Context(), spec, client)
	_, statErr := os.Stat(started)

	if attached != nil || !errors.Is(err, errNoImageCommand) ||
		!errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("run: %v, supervisor: %v", err, statErr)
	}

	_, err = provider.Launch(t.Context(), spec) // The stand-in ends at once.
	_, statErr = os.Stat(started)

	if !errors.Is(err, workload.ErrStopped) || statErr != nil {
		t.Fatalf("create: %v, supervisor: %v", err, statErr)
=======
// launchPrivate tries to start a workload from ref, and returns why it failed. It
// checks that nothing is left of it, and that no disk was made.
func launchPrivate(
	ctx context.Context, t *testing.T, reg *fixtureRegistry, ref string,
	pull func(context.Context, string) (string, error),
) error {
	t.Helper()

	var local Provider

	var spec workload.WorkloadSpec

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
// The command asks no other registry, and an interruption stays one.
func TestPrivateImageRefused(t *testing.T) {
	t.Parallel()

	reg := newFixtureRegistry(t)
	// It stands for every host, so it sees what the command asks for.
	site := &vmimagetest.Private{Registry: reg.Registry}
	reg.from.fetcher.Transport = site
	index, manifest := reg.publishAgents(t, "signed")

	_, err := reg.serverFills(t, reg.cache)(t.Context(), index)
	if err != nil {
		t.Fatal(err)
	}

	coded := func(err error, code, start string) {
		t.Helper()

		got, ok := errors.AsType[*errs.CodeError](err)
		if !ok || got.Code != code || !strings.HasPrefix(got.Message, start) {
			t.Errorf("%v, want %s: %s", err, code, start)
		}
	}

	for _, ref := range []string{":latest", "@" + index, "@" + manifest} {
		ref = workload.PrivateImage + ref

		for _, code := range []string{"server-unreachable", "image-not-signed"} {
			err = launchPrivate(t.Context(), t, reg, ref,
				func(context.Context, string) (string, error) {
					return "", &errs.CodeError{Code: code, Message: "Do this."}
				})
			coded(err, code, ref+": Do this.")
		}

		err = launchPrivate(t.Context(), t, reg, ref, nil)
		if !errors.Is(err, workload.ErrUnsupported) || !strings.Contains(err.Error(), ref) {
			t.Errorf("%s without a server: %v", ref, err)
		}
	}

	ref := workload.PrivateImage + "@" + index
	reg.cache = t.TempDir() // The command's cache is empty, and the server fills another.
	err = launchPrivate(t.Context(), t, reg, ref, reg.serverFills(t, t.TempDir()))
	coded(err, "image-cache-differs", ref+": The server downloaded the image, but it isn't "+
		"in this command's cache, "+reg.cache+". Start afakt server")

	ctx, cancel := context.WithCancel(t.Context())
	err = launchPrivate(ctx, t, reg, ref, func(ctx context.Context, _ string) (string, error) {
		cancel()

		return "", ctx.Err()
	})

	if _, ok := errors.AsType[*errs.CodeError](err); ok || !errors.Is(err, context.Canceled) {
		t.Errorf("interrupted: %v", err)
	}

	if asked := site.Asked(); len(asked) != 1 { // Only for the VM image.
		t.Errorf("the command asked %v", asked)
>>>>>>> 1467e0d5785e04153b780c8c022c7f2721b09fd3
	}
}
