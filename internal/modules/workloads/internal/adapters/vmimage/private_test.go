// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmimage_test

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"

	"go.tbhb.dev/afakt/internal/modules/faults"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	workloadfaults "go.tbhb.dev/afakt/internal/modules/workloads/faults"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmimage"
	"go.tbhb.dev/afakt/internal/platform/registryhttp"
	"go.tbhb.dev/afakt/internal/platform/retry"
	"go.tbhb.dev/afakt/internal/platform/testutil/vmimagetest"
)

var (
	errRoot = errors.New("no trusted root")

	_ error = syscall.Errno(0)
	_ error = (*fs.PathError)(nil)
)

// cutOff ends each download from the registry's storage after one byte, if cut says so.
type cutOff struct {
	*vmimagetest.Private

	cut bool
}

func (c cutOff) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := c.Private.RoundTrip(req)
	if err == nil && c.cut && req.URL.Host == vmimagetest.Storage {
		resp.Body = io.NopCloser(io.LimitReader(resp.Body, 1))
	}

	return resp, errors.Join(err)
}

func newPrivate(
	site http.RoundTripper,
	verify func(ctx context.Context, digest string, bundles [][]byte, trustDir string) error,
) vmimage.Private {
	var fetcher vmimage.Fetcher

	fetcher.Transport = site

	return vmimage.Private{Fetcher: fetcher, Verify: verify, Signature: errRefused, Root: errRoot}
}

// Each download checks the signature, and returns the digest that it checked. Only the first
// one gets the layer.
func TestPrivate(t *testing.T) {
	temporary, cache := t.TempDir(), t.TempDir()
	t.Setenv("TMPDIR", temporary)

	site := vmimagetest.PrivateSite(t, runtime.GOARCH)
	manifest, layer := site.Registry.Image(t, vmimagetest.PrivateRepo, runtime.GOARCH)
	index := site.Registry.Tagged(vmimagetest.PrivateRepo, "latest")

	var checked []string

	images := newPrivate(site, func(
		_ context.Context, digest string, bundles [][]byte, trustDir string,
	) error {
		checked = append(checked, digest+" "+string(bytes.Join(bundles, nil)))

		if trustDir != filepath.Join(cache, "sigstore") {
			t.Errorf("trusted root in %s", trustDir)
		}

		return nil
	})

	site.Registry.Sign(t, index, []byte("index"))
	site.Registry.Sign(t, manifest, []byte("manifest"))

	one, all := manifest.Digest.String(), index.Digest.String()
	token := secretToken(vmimagetest.PrivateToken)

	for reference, want := range map[string]string{
		"latest": all + " index", all: all + " index", one: one + " manifest",
	} {
		checked = nil

		image, err := images.Fetch(t.Context(), token, cache, reference, runtime.GOARCH, unwatched)
		if err != nil || !slices.Equal(checked, []string{want}) ||
			image.Digest != strings.Fields(want)[0] {
			t.Errorf("%s: %s, checked %q, %v", reference, image.Digest, checked, err)
		}
	}

	loads := slices.DeleteFunc(site.Registry.Downloads(), func(digest string) bool {
		return digest != layer.Digest.String()
	})
	left, err := os.ReadDir(temporary)

	if len(loads) != 1 || len(left) != 0 || err != nil {
		t.Errorf("%d downloads of the layer, and %v left: %v", len(loads), left, err)
	}
}

// Fetch lists the files of the image that it checked. Open gives a file of the cache, and one
// that's gone is as unknown as one that never was there.
func TestPrivateOpen(t *testing.T) {
	t.Parallel()

	cache, site := t.TempDir(), vmimagetest.PrivateSite(t, runtime.GOARCH)
	manifest, layer := site.Registry.Image(t, vmimagetest.PrivateRepo, runtime.GOARCH)
	images := newPrivate(site, func(context.Context, string, [][]byte, string) error { return nil })
	token := secretToken(vmimagetest.PrivateToken)

	var count func() int64

	image, err := images.Fetch(t.Context(), token, cache, "latest", runtime.GOARCH,
		func(done func() int64) { count = done })
	has := func(digest string, size int64) bool {
		return slices.Contains(image.Parts, workloads.ImageFile{Digest: digest, Size: size})
	}

	// The count has the bytes of the configuration and the layer, and not of the documents.
	if err != nil || !has(manifest.Digest.String(), manifest.Size) ||
		!has(layer.Digest.String(), layer.Size) || count == nil || count() < layer.Size {
		t.Fatalf("parts %v, %v", image.Parts, err)
	}

	expect := func(part, want string) {
		t.Helper()

		file, err := images.Open(cache, part)
		got := "open"

		if err != nil {
			got = err.Error()
		} else {
			err = file.Close()
			if err != nil {
				t.Error(err)
			}
		}

		if got != want {
			t.Errorf("%s: %s, want %s", part, got, want)
		}
	}

	expect(manifest.Digest.String(), "open")
	expect(layer.Digest.String(), "open")

	err = os.Remove(filepath.Join(cache, "blobs", layer.Digest.Encoded()))
	if err != nil {
		t.Fatal(err)
	}

	expect(layer.Digest.String(), "image-not-found")
}

// Only a digest that somebody asks for is unknown for good. The registry can briefly say
// "not found" about a configuration that a manifest names, so another try can get past that.
func TestProcessorsNotFound(t *testing.T) {
	t.Parallel()

	const absent = "sha256:0000000000000000000000000000000000000000000000000000000000000000"

	site := vmimagetest.PrivateSite(t, runtime.GOARCH)
	config := site.Registry.Put("", []byte("{}"))
	config.Digest = absent
	named := site.Registry.Manifest(t, config).Digest.String()
	images, token := newPrivate(site, nil), secretToken(vmimagetest.PrivateToken)

	_, err := images.Processors(t.Context(), token, t.TempDir(), named)
	_, unknown := images.Processors(t.Context(), token, t.TempDir(), absent)

	if !errors.Is(err, workloads.ErrImagePull) || !errors.Is(unknown, workloads.ErrImageNotFound) {
		t.Errorf("%v, %v", err, unknown)
	}
}

// unwatched takes no look at how far a download is.
func unwatched(func() int64) {}

// secretToken is a token in the test's own hands.
type secretToken string

func (s secretToken) Reveal() []byte { return []byte(s) }

// failingPull is a pull with something wrong, and the text of its error.
type failingPull struct {
	realm, token, reference string
	refuses                 string // Only this host answers with the status.
	status                  int
	cut                     bool
	signature               error // What the check of the signature says.
	want                    string
}

func (f failingPull) check(
	t *testing.T, title, cache string, site *vmimagetest.Private, log *slog.Logger,
) {
	t.Helper()

	site.Realm = cmp.Or(f.realm, "https://ghcr.io/token")
	site.Fail = func(req *http.Request) int {
		if !strings.Contains(req.URL.Host, f.refuses) {
			return 0
		}

		return f.status
	}

	verify := func(context.Context, string, [][]byte, string) error { return f.signature }
	images := newPrivate(cutOff{site, f.cut}, verify)
	images.Fetcher.Reporter = faults.LogReporter{Log: log}
	token := secretToken(cmp.Or(f.token, vmimagetest.PrivateToken))

	image, err := images.Fetch(t.Context(), token, cache, cmp.Or(f.reference, "latest"),
		runtime.GOARCH, unwatched)
	if err == nil || err.Error() != f.want || image.Digest != "" {
		t.Errorf("%s: %q, %v, want %s", title, image.Digest, err, f.want)
	}
}

// A failure is all in fixed words, so the whole text is compared. It gives no digest. The reports
// about the registry have no token and no signed address either.
func TestPrivateFailure(t *testing.T) {
	t.Parallel()

	const (
		unsigned, pull = "image-not-signed", "image-pull-failed: "
		refused        = "image-token-refused"
		damaged        = pull + "the transfer was interrupted or damaged"
		other          = pull + "the registry or the download failed"
	)

	site := vmimagetest.PrivateSite(t, runtime.GOARCH)

	logs := new(bytes.Buffer)
	log := slog.New(slog.NewTextHandler(logs, nil))
	full := &fs.PathError{Op: "write", Path: vmimagetest.PrivateToken, Err: syscall.ENOSPC}
	locked := &fs.PathError{Op: "open", Path: vmimagetest.PrivateToken, Err: fs.ErrPermission}

	//nolint:exhaustruct_v5 // A case names only what it changes.
	for title, test := range map[string]failingPull{
		"wrong token": {token: "hunter3", want: refused},
		"no access":   {status: http.StatusForbidden, want: refused},
		"no such tag": {reference: "v9", want: "image-not-found"},
		"outage":      {status: http.StatusInternalServerError, want: other},
		"storage refuses": {
			refuses: vmimagetest.Storage, status: http.StatusForbidden, want: refused,
		},
		"storage fails": {
			refuses: vmimagetest.Storage, status: http.StatusBadGateway, want: other,
		},
		"cut off":       {cut: true, want: damaged},
		"other port":    {realm: "https://ghcr.io:8443/token", want: pull + registryhttp.ErrOrigin.Error()},
		"bad signature": {signature: errRefused, want: unsigned},
		"many":          {signature: vmimage.ErrTooManySignatures, want: unsigned},
		"lost":          {signature: vmimage.ErrSignatureGone, want: unsigned},
		"no root": {
			signature: fmt.Errorf("%w: %w", errRoot, full),
			want:      pull + "Sigstore's trusted root can't be loaded",
		},
		"silent":    {signature: retry.ErrSilent, want: damaged},
		"damaged":   {signature: vmimage.ErrMismatch, want: damaged},
		"disk full": {signature: full, want: pull + "the disk is full"},
		"no cache":  {signature: locked, want: pull + "the cache can't be used"},
		"unknown":   {signature: net.ErrClosed, want: other},
	} {
		// The client's pauses between its attempts take no time in the bubble.
		cache := t.TempDir()
		synctest.Test(t, func(t *testing.T) { test.check(t, title, cache, site, log) })
	}

	checkReports(t, logs.String(), base64.StdEncoding.EncodeToString([]byte(site.SignIn)))
}

// checkReports expects reports about the registry and its storage, without anything secret.
func checkReports(t *testing.T, logs, basic string) {
	t.Helper()

	for _, fault := range []faults.FailureMode{
		workloadfaults.ImageRegistryUnreachable(),
		workloadfaults.ImageDownloadSlow(),
	} {
		if !strings.Contains(logs, "fault="+fault.String()) {
			t.Errorf("no report of %s: %s", fault, logs)
		}
	}

	for _, needle := range []string{"hunter", basic, "session", "signature="} {
		if strings.Contains(logs, needle) {
			t.Errorf("a report has %q: %s", needle, logs)
		}
	}
}
