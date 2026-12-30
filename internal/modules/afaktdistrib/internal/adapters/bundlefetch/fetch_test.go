// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package bundlefetch_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/adapters/bundlefetch"
	release "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/faults"
	"go.tbhb.dev/afakt/internal/platform/testutil/vmimagetest"
)

const (
	name          = "afakt-linux_amd64.tar.gz"
	platform      = "linux_amd64"
	archiveBody   = "archive"
	silentMode    = "silent"
	cancelled     = "cancelled"
	invalid       = "invalid release bundle"
	signatureBody = "signature"
)

// publish makes a digest-addressed artifact with two named layers.
func publish(t *testing.T, signature string) (*vmimagetest.Registry, release.Release, string) {
	t.Helper()

	reg := vmimagetest.New(t)
	archive := reg.Put("application/gzip", []byte(archiveBody))
	archive.Annotations = map[string]string{ocispec.AnnotationTitle: name}
	sig := reg.Put("application/json", []byte(signature))
	sig.Annotations = map[string]string{ocispec.AnnotationTitle: name + ".sigstore.json"}
	manifest := reg.Manifest(t, sig, archive, sig)

	var listed release.Release

	listed.Platforms = map[string]release.Platform{platform: {
		Address: reg.Host() + "/test/bundle@" + manifest.Digest.String(),
		Digest:  archive.Digest.String(), Size: archive.Size,
	}}

	return reg, listed, sig.Digest.String()
}

func TestArchive(t *testing.T) {
	t.Parallel()

	for mode, want := range map[string]string{
		"good": "", "ARCHIVE": "want 7 bytes", "archive extra": "got 8 bytes",
		silentMode: faults.ErrSilent.Error(), cancelled: context.Canceled.Error(),
	} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			run(t, mode, want)
		})
	}
}

func run(t *testing.T, mode, want string) {
	t.Helper()

	reg, listed, _ := publish(t, signatureBody)
	digest := listed.Platforms[platform].Digest
	ctx, cancel := context.WithCancel(t.Context())

	defer cancel()

	reg.SetIntercept(func(writer http.ResponseWriter, req *http.Request, _ []byte) bool {
		if want == "" || !strings.HasSuffix(req.URL.Path, "/blobs/"+digest) {
			return false
		}

		if mode == silentMode || mode == cancelled {
			stall(writer, req, mode, cancel)
		} else {
			_, _ = io.WriteString(writer, mode)
		}

		return true
	})

	dir := t.TempDir()
	fetcher := bundlefetch.Fetcher{Transport: reg.Transport()}

	if mode == silentMode {
		fetcher.Transport = faults.NewHTTPClient(reg.Transport(), 300*time.Millisecond).Transport
	}

	// No folder has the name before "..", so only the cleaned path leads to the file.
	err := fetcher.Archive(ctx, listed, platform, dir+"/missing/../"+name)
	if want == "" {
		checkFile(t, filepath.Join(dir, name), err)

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
		strings.Contains(err.Error(), invalid) {
		t.Fatalf("%s: broken download called invalid release bundle: %v", mode, err)
	}
}

type silent struct{}

func (silent) RoundTrip(request *http.Request) (*http.Response, error) {
	<-request.Context().Done()

	return nil, request.Context().Err()
}

func TestArchiveSilenceLimit(t *testing.T) {
	t.Parallel()

	var listed release.Release

	listed.Platforms = map[string]release.Platform{platform: {
		Address: "registry.test/bundle@sha256:" + strings.Repeat("a", 64),
		Digest:  "sha256:" + strings.Repeat("b", 64),
		Size:    7,
	}}

	synctest.Test(t, func(t *testing.T) {
		started := time.Now()
		err := bundlefetch.Fetcher{Transport: silent{}}.Archive(
			t.Context(), listed, platform, filepath.Join(t.TempDir(), name),
		)

		if !errors.Is(err, faults.ErrSilent) ||
			strings.Contains(err.Error(), invalid) {
			t.Fatalf("got %v, want %v alone", err, faults.ErrSilent)
		}

		if got := time.Since(started); got != 30*time.Second {
			t.Fatalf("gave up after %s, want 30s", got)
		}
	})
}

// The list decides, not the manifest: what differs from it is never downloaded.
func TestArchiveDiffersFromList(t *testing.T) {
	t.Parallel()

	for title, test := range map[string]struct {
		change func(*release.Platform)
		want   string
	}{
		"size": {func(p *release.Platform) { p.Size++ }, "want 8 bytes"},
		"digest": {
			func(p *release.Platform) { p.Digest = "sha256:" + strings.Repeat("b", 64) },
			"want 7 bytes, sha256:bbb",
		},
		"no size": {func(p *release.Platform) { p.Size = 0 }, invalid},
	} {
		t.Run(title, func(t *testing.T) {
			t.Parallel()

			reg, listed, _ := publish(t, signatureBody)
			bundle := listed.Platforms[platform]
			reg.SetIntercept(refuse(t, bundle.Digest))
			test.change(&bundle)
			listed.Platforms[platform] = bundle

			dir := t.TempDir()
			err := bundlefetch.Fetcher{Transport: reg.Transport()}.Archive(
				t.Context(), listed, platform, filepath.Join(dir, name),
			)
			checkFailure(t, dir, title, test.want, err)
		})
	}
}

// refuse fails the test when anything asks for the blob with digest.
func refuse(t *testing.T, digest string) func(http.ResponseWriter, *http.Request, []byte) bool {
	t.Helper()

	return func(_ http.ResponseWriter, req *http.Request, _ []byte) bool {
		if strings.HasSuffix(req.URL.Path, "/blobs/"+digest) {
			t.Errorf("%s %s asks for the archive", req.Method, req.URL.Path)
		}

		return false
	}
}

// signatureCase is one signature in the registry, what the registry sends instead
// of it, if anything, and the error to expect.
type signatureCase struct{ published, sent, want string }

func TestSignature(t *testing.T) {
	t.Parallel()

	const limit = 1 << 20

	for title, test := range map[string]signatureCase{
		"good":        {published: signatureBody, sent: "", want: ""},
		"largest":     {published: strings.Repeat("s", limit), sent: "", want: ""},
		"too large":   {published: strings.Repeat("s", limit+1), sent: "", want: invalid},
		"empty":       {published: "", sent: "", want: invalid},
		"other bytes": {published: signatureBody, sent: "SIGNATURE", want: "mismatched digest"},
	} {
		t.Run(title, func(t *testing.T) {
			t.Parallel()
			runSignature(t, test)
		})
	}
}

func runSignature(t *testing.T, test signatureCase) {
	t.Helper()

	reg, listed, sigDigest := publish(t, test.published)
	intercept := refuse(t, listed.Platforms[platform].Digest)

	if test.sent != "" {
		intercept = replace(intercept, sigDigest, test.sent)
	}

	reg.SetIntercept(intercept)

	got, err := bundlefetch.Fetcher{Transport: reg.Transport()}.Signature(
		t.Context(), listed, platform,
	)
	if test.want == "" {
		if err != nil || string(got) != test.published {
			t.Fatalf("got %d bytes, %v", len(got), err)
		}

		return
	}

	if err == nil || got != nil || !strings.Contains(err.Error(), test.want) {
		t.Fatalf("got %d bytes, %v, want %q", len(got), err, test.want)
	}
}

func TestSignatureNamesArchive(t *testing.T) {
	t.Parallel()

	// The same content gives both files the same digest.
	reg, listed, digest := publish(t, archiveBody)
	reg.SetIntercept(refuse(t, digest))

	got, err := bundlefetch.Fetcher{Transport: reg.Transport()}.Signature(
		t.Context(), listed, platform,
	)
	if err == nil || got != nil || !strings.Contains(err.Error(), "digest of the archive") {
		t.Fatalf("got %q, %v", got, err)
	}

	_, manifest, _ := strings.Cut(listed.Platforms[platform].Address, "@")
	if downloads := reg.Downloads(); !slices.Equal(downloads, []string{manifest}) {
		t.Fatalf("asked for %v, want only the manifest %s", downloads, manifest)
	}
}

// replace sends body for the blob with digest, and leaves the rest as it was.
func replace(
	next func(http.ResponseWriter, *http.Request, []byte) bool,
	digest, body string,
) func(http.ResponseWriter, *http.Request, []byte) bool {
	return func(writer http.ResponseWriter, req *http.Request, content []byte) bool {
		if !strings.HasSuffix(req.URL.Path, "/blobs/"+digest) {
			return next(writer, req, content)
		}

		_, _ = io.WriteString(writer, body)

		return true
	}
}

func TestMissingLayerNamesLayer(t *testing.T) {
	t.Parallel()

	for title, missing := range map[string]string{
		archiveBody:   name,
		signatureBody: name + ".sigstore.json",
	} {
		t.Run(title, func(t *testing.T) {
			t.Parallel()

			reg := vmimagetest.New(t)
			archive := reg.Put("application/gzip", []byte(archiveBody))
			archive.Annotations = map[string]string{ocispec.AnnotationTitle: name}
			sig := reg.Put("application/json", []byte(signatureBody))
			sig.Annotations = map[string]string{ocispec.AnnotationTitle: name + ".sigstore.json"}

			only := archive
			if title == archiveBody {
				only = sig
			}

			manifest := reg.Manifest(t, sig, only)

			var listed release.Release

			listed.Platforms = map[string]release.Platform{platform: {
				Address: reg.Host() + "/test/bundle@" + manifest.Digest.String(),
				Digest:  archive.Digest.String(), Size: archive.Size,
			}}

			fetcher := bundlefetch.Fetcher{Transport: reg.Transport()}

			_, err := fetcher.Signature(t.Context(), listed, platform)
			if title == archiveBody {
				err = fetcher.Archive(
					t.Context(), listed, platform, filepath.Join(t.TempDir(), name),
				)
			}

			if err == nil || !strings.Contains(err.Error(), "missing "+missing) {
				t.Fatalf("got %v, want missing %s", err, missing)
			}
		})
	}
}

func checkFile(t *testing.T, path string, err error) {
	t.Helper()

	got, readErr := os.ReadFile(path) //nolint:gosec // The test's own file.
	if errors.Join(err, readErr) != nil || string(got) != archiveBody {
		t.Fatalf("%q: %v, %v", got, err, readErr)
	}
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

// A failed request names the host that failed, and nothing else of its address.
func TestErrorNamesHost(t *testing.T) {
	t.Parallel()

	gone := vmimagetest.New(t)
	gone.Close()

	for title, test := range map[string]struct {
		location string // Where the registry sends the bundle's request, if anywhere.
		want     string
	}{
		"refused":  {location: "", want: ": connection refused"},
		"redirect": {location: gone.Host(), want: gone.Host() + ": connection refused"},
		// A host from a redirect goes to a terminal.
		"control characters": {location: "a%C2%9Bb.invalid", want: `a\u009bb.invalid: `},
		"port 443":           {location: "storage.invalid:443", want: "download: storage.invalid: "},
	} {
		t.Run(title, func(t *testing.T) {
			t.Parallel()

			reg, listed, _ := publish(t, signatureBody)
			if test.location == "" {
				reg.Close()
				test.want = reg.Host() + test.want
			}

			reg.SetIntercept(func(writer http.ResponseWriter, req *http.Request, _ []byte) bool {
				if !strings.HasSuffix(req.URL.Path, "/blobs/"+listed.Platforms[platform].Digest) {
					return false
				}

				address := "https://" + test.location + "/path?sig=secret"
				http.Redirect(writer, req, address, http.StatusTemporaryRedirect)

				return true
			})

			err := bundlefetch.Fetcher{Transport: reg.Transport()}.Archive(
				t.Context(), listed, platform, filepath.Join(t.TempDir(), name),
			)
			if err != nil {
				err = fmt.Errorf("download: %w", err)
			}

			if err == nil || !strings.Contains(err.Error(), test.want) ||
				strings.ContainsAny(err.Error(), "?") || strings.Contains(err.Error(), "secret") ||
				strings.Contains(err.Error(), "/path") {
				t.Fatalf("got %v, want %q", err, test.want)
			}
		})
	}
}
