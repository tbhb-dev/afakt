// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmimage_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage/vmimagetest"
)

const (
	arch       = "arm64"
	vmRepo     = "test/vm"
	imageRepo  = "test/alpine"
	quickLimit = 300 * time.Millisecond

	manifestCase = "manifest"
)

type intercept = func(http.ResponseWriter, *http.Request, []byte) bool

type fixture struct {
	registry        *vmimagetest.Registry
	fetcher         vmimage.Fetcher
	manifest, layer ocispec.Descriptor
}

func newFixture(t *testing.T) *fixture {
	t.Helper()

	var fix fixture

	fix.registry = vmimagetest.New(t)
	fix.manifest, fix.layer = fix.registry.Archive(
		t,
		vmRepo,
		vmimagetest.Tar(t, vmimagetest.VMFiles(arch)),
	)
	fix.fetcher.Cache, fix.fetcher.Transport = t.TempDir(), fix.registry.Transport()

	return &fix
}

func (fix *fixture) ref(repo string) string { return fix.registry.Host() + "/" + repo + ":latest" }

func (fix *fixture) archive(ctx context.Context, t *testing.T) (string, error) {
	t.Helper()

	dir := t.TempDir()

	err := fix.fetcher.Archive(ctx, fix.ref(vmRepo), arch, dir)
	if err != nil {
		return dir, fmt.Errorf("archive: %w", err)
	}

	return dir, nil
}

func checkFiles(t *testing.T, dir string) {
	t.Helper()

	for _, file := range vmimagetest.VMFiles(arch) {
		data, err := os.ReadFile( //nolint:gosec // Inside the test directory.
			filepath.Join(dir, file.Name),
		)
		if err != nil || string(data) != file.Data {
			t.Fatalf("%s: %q, %v", file.Name, data, err)
		}
	}

	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != len(vmimagetest.VMFiles(arch)) {
		t.Fatalf("unexpected entries: %v, %v", entries, err)
	}
}

func downloads(registry *vmimagetest.Registry, desc ocispec.Descriptor) int {
	count := 0

	for _, id := range registry.Downloads() {
		if id == desc.Digest.String() {
			count++
		}
	}

	return count
}

// slowly sends the layer in parts with a pause before each.
func slowly(layer ocispec.Descriptor, parts int, pause time.Duration) intercept {
	return func(writer http.ResponseWriter, req *http.Request, content []byte) bool {
		if !strings.HasSuffix(req.URL.Path, layer.Digest.String()) {
			return false
		}

		writer.Header().Set("Content-Length", strconv.Itoa(len(content)))

		size := len(content)/parts + 1
		for part := range slices.Chunk(content, size) {
			time.Sleep(pause)

			_, _ = writer.Write(part)
			_ = http.NewResponseController(writer).Flush()
		}

		return true
	}
}

// halfway sends half of the layer and then nothing.
func halfway(layer ocispec.Descriptor) intercept {
	return func(writer http.ResponseWriter, req *http.Request, content []byte) bool {
		if !strings.HasSuffix(req.URL.Path, layer.Digest.String()) {
			return false
		}

		writer.Header().Set("Content-Length", strconv.Itoa(len(content)))
		writer.Header().Set("Accept-Ranges", "bytes")

		_, _ = writer.Write(content[:len(content)/2])
		_ = http.NewResponseController(writer).Flush()

		<-req.Context().Done()

		return true
	}
}

// checkProgress expects a line for each image at first, and then nothing.
func checkProgress(t *testing.T, progress string, attempt int, refs ...string) {
	t.Helper()

	if attempt > 0 && progress != "" {
		t.Fatalf("progress on a cached fetch: %q", progress)
	}

	for _, ref := range refs {
		if attempt == 0 && !strings.Contains(progress, "Fetching "+ref) {
			t.Fatalf("no progress for %s: %q", ref, progress)
		}
	}
}

func TestSecondFetchDownloadsNothing(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	manifest, layer := fix.registry.Image(t, imageRepo, arch)

	var progress bytes.Buffer

	fix.fetcher.Progress = &progress

	for attempt := range 2 {
		progress.Reset()

		dir, err := fix.archive(t.Context(), t)
		if err != nil {
			t.Fatal(err)
		}

		checkFiles(t, dir)

		layout := t.TempDir()

		digest, err := fix.fetcher.Image(t.Context(), fix.ref(imageRepo), arch, layout)
		if err != nil || digest != manifest.Digest.String() {
			t.Fatalf("image: %s, %v", digest, err)
		}

		data, err := os.ReadFile( //nolint:gosec // Inside the test directory.
			filepath.Join(layout, "blobs/sha256", layer.Digest.Encoded()),
		)
		if err != nil || string(data) != "the layer of "+imageRepo {
			t.Fatalf("layer: %q, %v", data, err)
		}

		checkProgress(t, progress.String(), attempt, fix.ref(vmRepo), fix.ref(imageRepo))
	}

	for _, desc := range []ocispec.Descriptor{fix.manifest, fix.layer, manifest, layer} {
		if count := downloads(fix.registry, desc); count != 1 {
			t.Fatalf("%s downloaded %d times", desc.Digest, count)
		}
	}
}

func TestSlowRegistry(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	// The whole takes several silence limits, and each pause is well under one.
	fix.fetcher.Silence = quickLimit
	fix.registry.Intercept = slowly(fix.layer, 8, quickLimit/3)

	dir, err := fix.archive(t.Context(), t)
	if err != nil {
		t.Fatal(err)
	}

	checkFiles(t, dir)
}

func TestStoppedRegistry(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.fetcher.Silence = quickLimit
	fix.registry.Intercept = halfway(fix.layer)

	start := time.Now()

	_, err := fix.archive(t.Context(), t)
	if err == nil || !strings.Contains(err.Error(), "no data arrived") ||
		!strings.Contains(err.Error(), fix.ref(vmRepo)) || time.Since(start) > 10*time.Second {
		t.Fatalf("stalled fetch: %v", err)
	}

	_, err = os.Stat(filepath.Join(fix.fetcher.Cache, "blobs", fix.layer.Digest.Encoded()))
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial entry is visible: %v", err)
	}

	// The next fetch resumes where this one stopped.
	var asked string

	fix.registry.Intercept = func(_ http.ResponseWriter, req *http.Request, _ []byte) bool {
		if req.Header.Get("Range") != "" {
			asked = req.Header.Get("Range")
		}

		return false
	}

	dir, err := fix.archive(t.Context(), t)
	if err != nil {
		t.Fatal(err)
	}

	checkFiles(t, dir)

	if want := "bytes=" + strconv.FormatInt(
		fix.layer.Size/2,
		10,
	) + "-"; !strings.HasPrefix(
		asked,
		want,
	) {
		t.Fatalf("range %q, want %q", asked, want)
	}
}

// A damaged partial file doesn't block later fetches.
func TestDamagedPartialFile(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	partial := filepath.Join(fix.fetcher.Cache, "partial")

	err := os.MkdirAll(partial, 0o700)
	if err == nil {
		err = os.WriteFile(
			filepath.Join(partial, fix.layer.Digest.Encoded()),
			[]byte("damaged"),
			0o600,
		)
	}

	if err != nil {
		t.Fatal(err)
	}

	dir, err := fix.archive(t.Context(), t)
	if err != nil {
		t.Fatal(err)
	}

	checkFiles(t, dir)
}

func TestCallerContextEndsFetch(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.registry.Intercept = halfway(fix.layer)

	ctx, cancel := context.WithTimeout(t.Context(), quickLimit)
	defer cancel()

	start := time.Now()

	_, err := fix.archive(ctx, t)
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 10*time.Second {
		t.Fatalf("cancelled fetch: %v", err)
	}
}

func TestWrongDigest(t *testing.T) {
	t.Parallel()

	for _, name := range []string{manifestCase, "layer"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			checkWrongDigest(t, name == manifestCase)
		})
	}
}

func checkWrongDigest(t *testing.T, manifest bool) {
	t.Helper()

	fix := newFixture(t)

	wrong := fix.layer
	if manifest {
		wrong = fix.manifest
	}

	fix.registry.Intercept = func(writer http.ResponseWriter, req *http.Request, content []byte) bool {
		// The tag still resolves to the digest; only the content differs.
		if !strings.HasSuffix(req.URL.Path, wrong.Digest.String()) &&
			(!manifest || !strings.HasSuffix(req.URL.Path, "latest")) {
			return false
		}

		writer.Header().Set("Content-Length", strconv.Itoa(len(content)))
		_, _ = writer.Write(bytes.Repeat([]byte("x"), len(content)))

		return true
	}

	_, err := fix.archive(t.Context(), t)
	if err == nil || !strings.Contains(err.Error(), wrong.Digest.String()) ||
		!strings.Contains(err.Error(), "doesn't match its digest") {
		t.Fatalf("wrong content: %v", err)
	}

	entries, err := filepath.Glob(filepath.Join(fix.fetcher.Cache, "*", wrong.Digest.Encoded()))
	if err != nil || len(entries) != 0 {
		t.Fatalf("kept wrong content: %v, %v", entries, err)
	}
}

func TestDamagedCacheEntry(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)

	_, err := fix.archive(t.Context(), t)
	if err != nil {
		t.Fatal(err)
	}

	for _, desc := range []ocispec.Descriptor{fix.manifest, fix.layer} {
		entry := filepath.Join(fix.fetcher.Cache, "blobs", desc.Digest.Encoded())

		err = os.Chmod(entry, 0o600)
		if err == nil {
			err = os.WriteFile(entry, []byte("damaged"), 0o600)
		}

		if err != nil {
			t.Fatal(err)
		}
	}

	dir, err := fix.archive(t.Context(), t)
	if err != nil {
		t.Fatal(err)
	}

	checkFiles(t, dir)

	if downloads(fix.registry, fix.manifest) != 2 || downloads(fix.registry, fix.layer) != 2 {
		t.Fatalf("downloads: %v", fix.registry.Downloads())
	}
}

func TestConcurrentFetches(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.registry.Intercept = slowly(fix.layer, 4, 50*time.Millisecond)

	const callers = 2

	results := make(chan error, callers)
	dirs := []string{t.TempDir(), t.TempDir()}

	for _, dir := range dirs {
		go func() { results <- fix.fetcher.Archive(t.Context(), fix.ref(vmRepo), arch, dir) }()
	}

	for range callers {
		err := <-results
		if err != nil {
			t.Fatal(err)
		}
	}

	for _, dir := range dirs {
		checkFiles(t, dir)
	}

	if count := downloads(fix.registry, fix.layer); count != 1 {
		t.Fatalf("layer downloaded %d times", count)
	}
}

func TestUnreachableRegistry(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)

	_, err := fix.archive(t.Context(), t)
	if err != nil {
		t.Fatal(err)
	}

	fix.registry.Close()

	_, err = fix.archive(t.Context(), t)
	if err == nil || !strings.Contains(err.Error(), "can't be reached") ||
		!strings.Contains(err.Error(), "resolved to "+fix.manifest.Digest.String()) ||
		!strings.Contains(err.Error(), "offline") {
		t.Fatalf("unreachable: %v", err)
	}
}

// Errors keep neither a signed URL nor the registry's words.
func TestErrorsHideCredentials(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	fix.registry.Intercept = func(writer http.ResponseWriter, req *http.Request, _ []byte) bool {
		if req.URL.Query().Has("token") {
			writer.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(writer, `{"errors":[{"code":"DENIED","message":"hunter2"}]}`)

			return true
		}

		target := req.URL.Path + "?token=hunter2"
		//nolint:gosec // A test registry.
		http.Redirect(
			writer,
			req,
			target,
			http.StatusTemporaryRedirect,
		)

		return true
	}

	_, err := fix.archive(t.Context(), t)
	if err == nil || !strings.Contains(err.Error(), "403") ||
		strings.Contains(err.Error(), "hunter2") {
		t.Fatalf("refused: %v", err)
	}

	err = fix.fetcher.Archive(
		t.Context(),
		"user:hunter2@example.invalid/x:latest",
		arch,
		t.TempDir(),
	)
	if err == nil || !strings.Contains(err.Error(), "invalid image reference") ||
		strings.Contains(err.Error(), "hunter2") {
		t.Fatalf("bad reference: %v", err)
	}
}

func TestRejectedArchives(t *testing.T) {
	t.Parallel()

	good := vmimagetest.VMFiles(arch)
	cases := map[string]struct {
		files []vmimagetest.File
		want  string
	}{
		"checksum":     {replaced(good, "kernel", "bad"), "checksums"},
		"architecture": {vmimagetest.VMFiles("amd64"), "architecture"},
		"incomplete": {
			replaced(good, "SHA256SUMS", vmimagetest.Sums(good[:1])), "checksums",
		},
		"missing": {good[1:], "architecture is missing"},
		"twice":   {append(slices.Clone(good), good[1]), "isn't one plain file"},
	}

	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fix := newFixture(t)
			manifest, layer := fix.registry.Archive(t, vmRepo, vmimagetest.Tar(t, test.files))

			_, err := fix.archive(t.Context(), t)
			if err == nil || !strings.Contains(err.Error(), test.want) ||
				!strings.Contains(err.Error(), manifest.Digest.String()) {
				t.Fatalf("accepted: %v", err)
			}

			_, err = os.Stat(
				filepath.Join(fix.fetcher.Cache, "blobs", layer.Digest.Encoded()),
			)
			if !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("bad archive stayed cached: %v", err)
			}
		})
	}
}

func replaced(files []vmimagetest.File, name, data string) []vmimagetest.File {
	out := slices.Clone(files)
	for i := range out {
		if out[i].Name == name {
			out[i].Data = data
		}
	}

	return out
}

// Only the named files leave the archive.
func TestOtherEntriesStayPacked(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)

	files := append(vmimagetest.VMFiles(arch),
		vmimagetest.File{Name: "../escape", Data: "x"}, vmimagetest.File{Name: "extra", Data: "x"})
	fix.registry.Archive(t, vmRepo, vmimagetest.Tar(t, files))

	dir, err := fix.archive(t.Context(), t)
	if err != nil {
		t.Fatal(err)
	}

	checkFiles(t, dir)
}

func TestRejectedManifests(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	config := fix.registry.Put(ocispec.MediaTypeEmptyJSON, []byte("{}"))
	other := fix.registry.Put("application/x-tar", []byte("tar"))
	huge := fix.layer
	huge.Size = 1 << 40

	for name, layers := range map[string][]ocispec.Descriptor{
		"invalid VM archive layer": {other},
		"and the limit is":         {huge},
	} {
		fix.registry.Tag(vmRepo, "latest", fix.registry.Manifest(t, config, layers...))

		_, err := fix.archive(t.Context(), t)
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Fatalf("%s: %v", name, err)
		}
	}

	_, _ = fix.registry.Image(t, imageRepo, "amd64")

	_, err := fix.fetcher.Image(t.Context(), fix.ref(imageRepo), arch, t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "no image for linux/arm64") {
		t.Fatalf("other architecture: %v", err)
	}
}
