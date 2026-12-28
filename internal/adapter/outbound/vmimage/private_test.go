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

	"go.tbhb.dev/afakt/internal/adapter/outbound/registryhttp"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage/vmimagetest"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/faults"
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

// Each download checks the signature, and returns the digest that it checked with the files of
// the image. Only the first one gets the layer.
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
	// The configuration is the other file of the image.
	files := []string{one, layer.Digest.String()}
	token := port.NewSecretValue([]byte(vmimagetest.PrivateToken))

	for reference, want := range map[string]string{
		"latest": all + " index", all: all + " index", one: one + " manifest",
	} {
		checked = nil

		image, err := images.Fetch(t.Context(), token, cache, reference)
		if err != nil || !slices.Equal(checked, []string{want}) ||
			image.Digest != strings.Fields(want)[0] {
			t.Errorf("%s: %s, checked %q, %v", reference, image.Digest, checked, err)
		}

		checkFiles(t, image, all, files)
	}

	loads := slices.DeleteFunc(site.Registry.Downloads(), func(digest string) bool {
		return digest != layer.Digest.String()
	})
	left, err := os.ReadDir(temporary)

	if len(loads) != 1 || len(left) != 0 || err != nil {
		t.Errorf("%d downloads of the layer, and %v left: %v", len(loads), left, err)
	}
}

// checkFiles expects the digests of the pulled image's files: these, its configuration, and the
// index if that's what was pulled.
func checkFiles(t *testing.T, image workload.SignedImage, index string, files []string) {
	t.Helper()

	count := len(files) + 1
	if image.Digest == index {
		count++
	}

	missing := slices.ContainsFunc(files, func(file string) bool {
		return !slices.Contains(image.Parts, file)
	})
	if len(image.Parts) != count || !slices.Contains(image.Parts, image.Digest) || missing {
		t.Errorf("%s: files %q", image.Digest, image.Parts)
	}
}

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
	token := port.NewSecretValue([]byte(cmp.Or(f.token, vmimagetest.PrivateToken)))

	image, err := images.Fetch(t.Context(), token, cache, cmp.Or(f.reference, "latest"))
	if err == nil || err.Error() != f.want || image.Digest != "" || image.Parts != nil {
		t.Errorf("%s: %v, %v, want %s", title, image, err, f.want)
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
		"silent":    {signature: faults.ErrSilent, want: damaged},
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

	for _, fault := range []faults.Fault{faults.ImageRegistryUnreachable, faults.ImageDownloadSlow} {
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

// cacheWith returns a cache with a folder for its files.
func cacheWith(t *testing.T) (string, string) {
	t.Helper()

	cache := t.TempDir()
	blobs := filepath.Join(cache, "blobs")

	err := os.Mkdir(blobs, 0o700)
	if err != nil {
		t.Fatal(err)
	}

	return cache, blobs
}

// An open file of the cache has a media type if it's an index or a manifest, and stays readable
// after its deletion.
func TestPrivateOpen(t *testing.T) {
	t.Parallel()

	const manifestType = "application/vnd.oci.image.manifest.v1+json"

	images := newPrivate(nil, nil)
	cache, blobs := cacheWith(t)

	for name, want := range map[string]struct{ content, mediaType string }{
		"manifest": {`{"mediaType":"` + manifestType + `"}`, manifestType},
		"layer":    {"a layer", ""},
		"large":    {`{"mediaType":"x"}` + strings.Repeat(" ", 4<<20), ""},
	} {
		path := filepath.Join(blobs, name)

		err := os.WriteFile(path, []byte(want.content), 0o400)
		if err != nil {
			t.Fatal(err)
		}

		file, err := images.Open(cache, "sha256:"+name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		removed := os.Remove(path)
		content, err := io.ReadAll(file)
		err = errors.Join(removed, err, file.Close())

		if err != nil || string(content) != want.content || file.MediaType != want.mediaType {
			t.Errorf("%s: media type %q, %d bytes, %v", name, file.MediaType, len(content), err)
		}
	}
}

// A file that isn't there is no image, and a link is none that can be read.
func TestPrivateOpenFails(t *testing.T) {
	t.Parallel()

	images := newPrivate(nil, nil)
	cache, blobs := cacheWith(t)

	err := os.Symlink("elsewhere", filepath.Join(blobs, "link"))
	if err != nil {
		t.Fatal(err)
	}

	for part, want := range map[string]error{
		"sha256:gone": workload.ErrImageNotFound, "sha256:link": workload.ErrImagePull,
	} {
		file, err := images.Open(cache, part)
		if !errors.Is(err, want) || file.ReadSeekCloser != nil {
			t.Errorf("%s: %v, want %v", part, err, want)
		}
	}
}
