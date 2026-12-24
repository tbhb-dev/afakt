// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package bundlefetch_test

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"go.tbhb.dev/afakt/internal/adapter/outbound/bundlefetch"
	"go.tbhb.dev/afakt/internal/adapter/outbound/registryhttp"
	"go.tbhb.dev/afakt/internal/adapter/outbound/releaselist"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage/vmimagetest"
)

const (
	name      = "afakt-linux_amd64.tar.gz"
	cancelled = "cancelled"
)

// publish makes a digest-addressed artifact with two named layers.
func publish(t *testing.T) (*vmimagetest.Registry, releaselist.Release) {
	t.Helper()

	reg := vmimagetest.New(t)
	archive := reg.Put("application/gzip", []byte("archive"))
	archive.Annotations = map[string]string{ocispec.AnnotationTitle: name}
	sig := reg.Put("application/json", []byte("signature"))
	sig.Annotations = map[string]string{ocispec.AnnotationTitle: name + ".sigstore.json"}
	manifest := reg.Manifest(t, sig, archive, sig)

	var release releaselist.Release

	release.Platforms = map[string]releaselist.Platform{"linux_amd64": {
		Address: reg.Host() + "/test/bundle@" + manifest.Digest.String(),
		Digest:  archive.Digest.String(), Size: archive.Size,
	}}

	return reg, release
}

func TestFetch(t *testing.T) {
	t.Parallel()

	for mode, want := range map[string]string{
		"good": "", "ARCHIVE": "want 7 bytes", "archive extra": "got 8 bytes",
		"silent": registryhttp.ErrSilent.Error(), cancelled: context.Canceled.Error(),
	} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			run(t, mode, want)
		})
	}
}

func run(t *testing.T, mode, want string) {
	t.Helper()

	reg, release := publish(t)
	digest := release.Platforms["linux_amd64"].Digest
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)

	defer cancel()

	reg.Intercept = func(writer http.ResponseWriter, req *http.Request, _ []byte) bool {
		if want == "" || req.Method != http.MethodGet ||
			!strings.HasSuffix(req.URL.Path, "/blobs/"+digest) {
			return false
		}

		if mode == "silent" || mode == cancelled {
			stall(writer, req, mode, cancel)
		} else {
			_, _ = io.WriteString(writer, mode)
		}

		return true
	}

	dir := t.TempDir()
	f := bundlefetch.Fetcher{
		Transport: &registryhttp.Transport{Base: reg.Transport(), Limit: 300 * time.Millisecond},
	}

	err := f.Fetch(ctx, release, "linux_amd64", dir)
	if want == "" {
		checkFiles(t, dir, err)

		return
	}

	entries, readErr := os.ReadDir(dir)
	if err == nil || readErr != nil || len(entries) != 0 || !strings.Contains(err.Error(), want) {
		t.Fatalf("%s: %v, remaining files %v, read error %v", mode, err, entries, readErr)
	}
}

func checkFiles(t *testing.T, dir string, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}

	for file, want := range map[string]string{name: "archive", name + ".sigstore.json": "signature"} {
		//nolint:gosec // Files in this test's temporary directory.
		got, readErr := os.ReadFile(filepath.Join(dir, file))
		if readErr != nil || string(got) != want {
			t.Fatalf("%s: %q, %v", file, got, readErr)
		}
	}

	t.Logf("downloaded %s and its signature by digest", name)
}

func stall(writer http.ResponseWriter, req *http.Request, mode string, cancel context.CancelFunc) {
	writer.Header().Set("Content-Length", "7")
	_, _ = io.WriteString(writer, "a")
	_ = http.NewResponseController(writer).Flush()

	if mode == cancelled {
		cancel()
	}

	<-req.Context().Done()
}
