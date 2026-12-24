// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmimage_test

import (
	"bytes"
	"context"
	"errors"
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
	"go.tbhb.dev/afakt/internal/support/faults"
)

const (
	imageArch = "arm64"
	imageRepo = "test/alpine"
	imageWait = time.Second
)

type intercept = func(http.ResponseWriter, *http.Request, []byte) bool

type imageFixture struct {
	registry        *vmimagetest.Registry
	fetcher         vmimage.Fetcher
	reference       string
	manifest, layer ocispec.Descriptor
}

func newImageFixture(t *testing.T) *imageFixture {
	t.Helper()

	var fix imageFixture

	fix.registry = vmimagetest.New(t)
	fix.manifest, fix.layer = fix.registry.Image(t, imageRepo, imageArch)
	fix.reference = fix.registry.Host() + "/" + imageRepo + ":latest"
	fix.fetcher.Cache, fix.fetcher.Transport = t.TempDir(), fix.registry.Transport()

	return &fix
}

// image fetches into a new layout, and checks what a success puts there.
func (fix *imageFixture) image(ctx context.Context, t *testing.T) error {
	t.Helper()

	layout := t.TempDir()

	digest, err := fix.fetcher.Image(ctx, fix.reference, imageArch, layout)
	if err != nil {
		return errors.Join(err)
	}

	data, err := os.ReadFile( //nolint:gosec // Inside the test directory.
		filepath.Join(layout, "blobs/sha256", fix.layer.Digest.Encoded()),
	)
	if digest != fix.manifest.Digest.String() || string(data) != "the layer of "+imageRepo {
		t.Errorf("image %s, layer %q, %v", digest, data, err)
	}

	return nil
}

func (fix *imageFixture) downloads(desc ocispec.Descriptor) int {
	ids := fix.registry.Downloads()

	return len(slices.DeleteFunc(ids, func(id string) bool { return id != desc.Digest.String() }))
}

// slowly sends the layer in parts with a pause before each.
func slowly(layer ocispec.Descriptor, parts int, pause time.Duration) intercept {
	return func(writer http.ResponseWriter, req *http.Request, content []byte) bool {
		if !strings.HasSuffix(req.URL.Path, layer.Digest.String()) {
			return false
		}

		writer.Header().Set("Content-Length", strconv.Itoa(len(content)))

		for part := range slices.Chunk(content, len(content)/parts+1) {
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

func TestImageSecondFetchDownloadsNothing(t *testing.T) {
	t.Parallel()

	fix := newImageFixture(t)

	var progress bytes.Buffer

	for attempt := range 2 {
		progress.Reset()

		fix.fetcher.Progress = new(vmimage.Progress)
		fix.fetcher.Progress.Out = &progress

		err := fix.image(t.Context(), t)
		drawn := strings.Contains(progress.String(), "Fetching images")

		if err != nil || drawn != (attempt == 0) {
			t.Fatalf("attempt %d: %q, %v", attempt, progress.String(), err)
		}
	}

	if fix.downloads(fix.manifest) != 1 || fix.downloads(fix.layer) != 1 {
		t.Fatalf("downloads: %v", fix.registry.Downloads())
	}
}

func TestImageDigestCachedOffline(t *testing.T) {
	t.Parallel()

	fix := newImageFixture(t)
	fix.reference = fix.registry.Host() + "/" + imageRepo + "@" + fix.manifest.Digest.String()

	err := fix.image(t.Context(), t)
	if err != nil {
		t.Fatal(err)
	}

	// Shut down the registry: a cached digest image must need no network at all.
	fix.registry.Close()

	err = fix.image(t.Context(), t)
	if err != nil {
		t.Fatalf("cached digest fetch hit the network: %v", err)
	}
}

func TestImageSlowRegistry(t *testing.T) {
	t.Parallel()

	fix := newImageFixture(t)
	// The whole takes several silence limits, and each pause is well under one.
	fix.fetcher.Silence = imageWait
	fix.registry.Intercept = slowly(fix.layer, 8, imageWait/5)

	err := fix.image(t.Context(), t)
	if err != nil {
		t.Fatal(err)
	}
}

func TestImageStoppedRegistry(t *testing.T) {
	t.Parallel()

	fix := newImageFixture(t)
	fix.fetcher.Silence = imageWait
	fix.registry.Intercept = halfway(fix.layer)

	start := time.Now()

	err := fix.image(t.Context(), t)

	fault, _ := faults.Of(err)
	if err == nil || fault != faults.ImageDownloadSlow ||
		!strings.Contains(err.Error(), "no data arrived") ||
		!strings.Contains(err.Error(), fix.reference) || time.Since(start) > 10*time.Second {
		t.Fatalf("stalled fetch: %v", err)
	}

	_, err = os.Stat(filepath.Join(fix.fetcher.Cache, "blobs", fix.layer.Digest.Encoded()))
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial entry is visible: %v", err)
	}

	// The next fetch resumes where this one stopped.
	var asked string

	fix.registry.Intercept = func(_ http.ResponseWriter, req *http.Request, _ []byte) bool {
		asked += req.Header.Get("Range")

		return false
	}

	err = fix.image(t.Context(), t)
	want := "bytes=" + strconv.FormatInt(fix.layer.Size/2, 10) + "-"

	if err != nil || !strings.HasPrefix(asked, want) {
		t.Fatalf("range %q, want %q: %v", asked, want, err)
	}
}

// A damaged partial file doesn't block later fetches.
func TestImageDamagedPartialFile(t *testing.T) {
	t.Parallel()

	fix := newImageFixture(t)
	partial := filepath.Join(fix.fetcher.Cache, "partial", fix.layer.Digest.Encoded())

	err := errors.Join(os.MkdirAll(filepath.Dir(partial), 0o700),
		os.WriteFile(partial, []byte("damaged"), 0o600),
		fix.image(t.Context(), t))
	if err != nil {
		t.Fatal(err)
	}
}

func TestImageCallerContextEndsFetch(t *testing.T) {
	t.Parallel()

	fix := newImageFixture(t)
	fix.registry.Intercept = halfway(fix.layer)

	ctx, cancel := context.WithTimeout(t.Context(), imageWait)
	defer cancel()

	err := fix.image(ctx, t)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("cancelled fetch: %v", err)
	}
}

func TestImageConcurrentFetches(t *testing.T) {
	t.Parallel()

	fix := newImageFixture(t)
	fix.registry.Intercept = slowly(fix.layer, 4, 50*time.Millisecond)

	results := make(chan error)

	for range 2 {
		layout := t.TempDir()

		go func() {
			_, err := fix.fetcher.Image(t.Context(), fix.reference, imageArch, layout)
			results <- err
		}()
	}

	err := errors.Join(<-results, <-results)
	if err != nil || fix.downloads(fix.layer) != 1 {
		t.Fatalf("layer downloaded %d times: %v", fix.downloads(fix.layer), err)
	}
}

func TestImageWrongDigest(t *testing.T) {
	t.Parallel()

	fix := newImageFixture(t)

	// The manifest comes first: once it's cached, it isn't asked for again.
	for _, wrong := range []ocispec.Descriptor{fix.manifest, fix.layer} {
		fix.registry.Intercept = func(writer http.ResponseWriter, req *http.Request, content []byte) bool {
			if !strings.HasSuffix(req.URL.Path, wrong.Digest.String()) {
				return false
			}

			_, _ = writer.Write(bytes.Repeat([]byte("x"), len(content)))

			return true
		}

		err := fix.image(t.Context(), t)
		if err == nil || !strings.Contains(err.Error(), wrong.Digest.String()) ||
			!strings.Contains(err.Error(), "doesn't match its digest") {
			t.Fatalf("wrong content: %v", err)
		}

		entries, err := filepath.Glob(filepath.Join(fix.fetcher.Cache, "*", wrong.Digest.Encoded()))
		if err != nil || len(entries) != 0 {
			t.Fatalf("kept wrong content: %v, %v", entries, err)
		}
	}
}

// Each bad image is refused, and so is a length that the registry overstates.
func TestImageRefused(t *testing.T) {
	t.Parallel()

	fix := newImageFixture(t)
	other := fix.registry.Put(ocispec.MediaTypeImageConfig,
		[]byte(`{"os":"linux","architecture":"amd64"}`))
	huge, large, config := fix.layer, fix.layer, other
	huge.Size, large.Size, config.Size = 1<<40, 2<<30, 4<<20+1

	for want, manifest := range map[string]ocispec.Descriptor{
		"isn't built for linux/arm64": fix.registry.Manifest(t, other, fix.layer),
		"and the limit is":            fix.registry.Manifest(t, other, huge),
		"more than 128 layers": fix.registry.Manifest(t, other,
			slices.Repeat([]ocispec.Descriptor{fix.layer}, 129)...),
		"more than 4294967296 bytes": fix.registry.Manifest(t, other, large, large),
		"is no image manifest":       other,
		"has 4194305 bytes":          fix.registry.Manifest(t, config, fix.layer),
		"has 4194306 bytes": fix.registry.Put(ocispec.MediaTypeImageIndex, []byte(`{"manifests":[{"size":4194306,`+
			`"platform":{"os":"linux","architecture":"arm64"},"digest":"`+fix.layer.Digest.String()+`"}]}`)),
	} {
		fix.registry.Tag(imageRepo, "latest", manifest)

		err := fix.image(t.Context(), t)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}

	fix.registry.Image(t, imageRepo, "amd64")

	err := fix.image(t.Context(), t)
	if err == nil || !strings.Contains(err.Error(), "no image for linux/arm64") {
		t.Errorf("other architecture: %v", err)
	}

	fix.registry.Intercept = func(writer http.ResponseWriter, _ *http.Request, _ []byte) bool {
		writer.Header().Set("Content-Length", strconv.Itoa(1<<30))

		return true
	}

	err = fix.image(t.Context(), t)
	if err == nil || !strings.Contains(err.Error(), "and the limit is") {
		t.Errorf("overstated length: %v", err)
	}

	fix.reference = "user:hunter2@example.invalid/x:latest"

	err = fix.image(t.Context(), t)
	if err == nil || strings.Contains(err.Error(), "hunter2") {
		t.Errorf("bad reference: %v", err)
	}
}
