// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package bundlefetch_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"go.tbhb.dev/afakt/internal/adapter/outbound/bundlefetch"
	"go.tbhb.dev/afakt/internal/adapter/outbound/registryhttp"
	"go.tbhb.dev/afakt/internal/adapter/outbound/releaselist"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage/vmimagetest"
)

const (
	name        = "afakt-linux_amd64.tar.gz"
	platform    = "linux_amd64"
	archiveBody = "archive"
	silentMode  = "silent"
	cancelled   = "cancelled"
)

// publish makes a digest-addressed artifact with two named layers.
func publish(t *testing.T) (*vmimagetest.Registry, releaselist.Release, string) {
	t.Helper()

	reg := vmimagetest.New(t)
	archive := reg.Put("application/gzip", []byte(archiveBody))
	archive.Annotations = map[string]string{ocispec.AnnotationTitle: name}
	sig := reg.Put("application/json", []byte("signature"))
	sig.Annotations = map[string]string{ocispec.AnnotationTitle: name + ".sigstore.json"}
	manifest := reg.Manifest(t, sig, archive, sig)

	var release releaselist.Release

	release.Platforms = map[string]releaselist.Platform{platform: {
		Address: reg.Host() + "/test/bundle@" + manifest.Digest.String(),
		Digest:  archive.Digest.String(), Size: archive.Size,
	}}

	return reg, release, sig.Digest.String()
}

func TestFetch(t *testing.T) {
	t.Parallel()

	for mode, want := range map[string]string{
		"good": "", "ARCHIVE": "want 7 bytes", "archive extra": "got 8 bytes",
		silentMode: registryhttp.ErrSilent.Error(), cancelled: context.Canceled.Error(),
	} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			run(t, mode, want)
		})
	}
}

func run(t *testing.T, mode, want string) {
	t.Helper()

	reg, release, _ := publish(t)
	digest := release.Platforms[platform].Digest
	ctx, cancel := context.WithCancel(t.Context())

	defer cancel()

	reg.Intercept = func(writer http.ResponseWriter, req *http.Request, _ []byte) bool {
		if want == "" || !strings.HasSuffix(req.URL.Path, "/blobs/"+digest) {
			return false
		}

		if mode == silentMode || mode == cancelled {
			stall(writer, req, mode, cancel)
		} else {
			_, _ = io.WriteString(writer, mode)
		}

		return true
	}

	dir := t.TempDir()

	transport := reg.Transport()
	if mode == silentMode {
		transport = &registryhttp.Transport{Base: transport, Limit: 300 * time.Millisecond}
	}

	err := bundlefetch.Fetcher{Transport: transport}.Fetch(ctx, release, platform, dir)
	if want == "" {
		checkFiles(t, dir, err)

		return
	}

	checkFailure(t, dir, mode, want, err)
}

func checkFailure(t *testing.T, dir, mode, want string, err error) {
	t.Helper()

	entries, readErr := os.ReadDir(dir)
	if err == nil || readErr != nil || len(entries) != 0 || !strings.Contains(err.Error(), want) {
		t.Fatalf("%s: %v, remaining files %v, read error %v", mode, err, entries, readErr)
	}

	if (mode == silentMode || mode == cancelled) && err != nil &&
		strings.Contains(err.Error(), "invalid release bundle") {
		t.Fatalf("%s: broken download called invalid release bundle: %v", mode, err)
	}
}

type silent struct{}

func (silent) RoundTrip(request *http.Request) (*http.Response, error) {
	<-request.Context().Done()

	return nil, request.Context().Err() //nolint:wrapcheck // As a transport does.
}

func TestFetchSilenceLimit(t *testing.T) {
	t.Parallel()

	var release releaselist.Release

	release.Platforms = map[string]releaselist.Platform{platform: {
		Address: "registry.test/bundle@sha256:" + strings.Repeat("a", 64),
		Digest:  "sha256:" + strings.Repeat("b", 64),
		Size:    7,
	}}

	synctest.Test(t, func(t *testing.T) {
		started := time.Now()
		err := bundlefetch.Fetcher{Transport: silent{}}.Fetch(
			t.Context(), release, platform, t.TempDir(),
		)

		if !errors.Is(err, registryhttp.ErrSilent) ||
			strings.Contains(err.Error(), "invalid release bundle") {
			t.Fatalf("got %v, want %v alone", err, registryhttp.ErrSilent)
		}

		if got := time.Since(started); got != 30*time.Second {
			t.Fatalf("gave up after %s, want 30s", got)
		}
	})
}

func TestFetchRemovesArchiveWhenSignatureFails(t *testing.T) {
	t.Parallel()

	reg, release, sigDigest := publish(t)
	archiveDigest := release.Platforms[platform].Digest
	archiveFetched := false

	reg.Intercept = func(writer http.ResponseWriter, req *http.Request, _ []byte) bool {
		if strings.HasSuffix(req.URL.Path, "/blobs/"+archiveDigest) {
			archiveFetched = true

			return false
		}

		if strings.HasSuffix(req.URL.Path, "/blobs/"+sigDigest) {
			_, _ = io.WriteString(writer, "SIGNATURE")

			return true
		}

		return false
	}

	dir := t.TempDir()
	err := bundlefetch.Fetcher{Transport: reg.Transport()}.Fetch(
		t.Context(), release, platform, dir,
	)

	entries, readErr := os.ReadDir(dir)
	if !archiveFetched || err == nil || readErr != nil || len(entries) != 0 ||
		!strings.Contains(err.Error(), "want 9 bytes") {
		t.Fatalf(
			"archive fetched %t: %v, remaining files %v, read error %v",
			archiveFetched, err, entries, readErr,
		)
	}
}

func TestFetchMissingLayerNamesLayer(t *testing.T) {
	t.Parallel()

	for title, missing := range map[string]string{
		archiveBody: name,
		"signature": name + ".sigstore.json",
	} {
		t.Run(title, func(t *testing.T) {
			t.Parallel()

			reg := vmimagetest.New(t)
			archive := reg.Put("application/gzip", []byte(archiveBody))
			archive.Annotations = map[string]string{ocispec.AnnotationTitle: name}
			sig := reg.Put("application/json", []byte("signature"))
			sig.Annotations = map[string]string{ocispec.AnnotationTitle: name + ".sigstore.json"}

			only := archive
			if title == archiveBody {
				only = sig
			}

			manifest := reg.Manifest(t, sig, only)

			var release releaselist.Release

			release.Platforms = map[string]releaselist.Platform{platform: {
				Address: reg.Host() + "/test/bundle@" + manifest.Digest.String(),
				Digest:  archive.Digest.String(), Size: archive.Size,
			}}

			err := bundlefetch.Fetcher{Transport: reg.Transport()}.Fetch(
				t.Context(), release, platform, t.TempDir(),
			)
			if err == nil || !strings.Contains(err.Error(), "missing "+missing) {
				t.Fatalf("got %v, want missing %s", err, missing)
			}
		})
	}
}

func checkFiles(t *testing.T, dir string, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}

	for file, want := range map[string]string{name: archiveBody, name + ".sigstore.json": "signature"} {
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
