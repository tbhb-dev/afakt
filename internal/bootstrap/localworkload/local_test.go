// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package localworkload //nolint:testpackage // Test the private workload matching predicate.

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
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
	"go.tbhb.dev/afakt/internal/adapter/outbound/releasebundle"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage/vmimagetest"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/files/host"
	"go.tbhb.dev/afakt/internal/support/faults"
)

const privateHost, privateRepo, latest = "ghcr.io", "tbhb-dev/afakt-workload-agents", "latest"

// privateSite stands for GitHub's registry, with the private image for this computer.
// In the end, only the registry itself may have seen credentials.
func privateSite(t *testing.T) *vmimagetest.Private {
	t.Helper()

	registry := vmimagetest.New(t)
	registry.Image(t, privateRepo, runtime.GOARCH)

	site := &vmimagetest.Private{
		Registry: registry, Host: privateHost, SignIn: "tbhb-agent:hunter2",
		Realm: "https://" + privateHost + "/token", Fail: nil,
	}

	t.Cleanup(func() {
		for host, signedIn := range site.Asked() {
			if signedIn != (host == privateHost) {
				t.Errorf("%s got credentials: %t", host, signedIn)
			}
		}
	})

	return site
}

// Each pull checks the signature, while the cleanup of the cache has to wait. Only the
// first one downloads.
func TestPullImage(t *testing.T) {
	temporary, cache := t.TempDir(), t.TempDir()
	t.Setenv("TMPDIR", temporary)

	site := privateSite(t)
	manifest, layer := site.Registry.Image(t, privateRepo, runtime.GOARCH)
	index := site.Registry.Tagged(privateRepo, latest)

	var checked []string

	puller := imagePull{transport: site, verify: func(
		_ context.Context, digest string, bundles [][]byte, trustDir string,
	) error {
		checked = append(checked, digest+" "+string(bytes.Join(bundles, nil)))

		_, err := host.New().TryLock(filepath.Join(cache, "lock"), files.Exclusive)
		if !errors.Is(err, files.ErrLocked) || trustDir != filepath.Join(cache, "sigstore") {
			t.Errorf("%s, and the cache's lock: %v", trustDir, err)
		}

		return nil
	}}

	site.Registry.Sign(t, index, []byte("index"))
	site.Registry.Sign(t, manifest, []byte("manifest"))

	one, all := manifest.Digest.String(), index.Digest.String()
	token := port.NewSecretValue([]byte("hunter2"))

	for reference, want := range map[string]string{
		latest: all + " index", all: all + " index", one: one + " manifest",
	} {
		checked = nil

		digest, err := puller.pull(t.Context(), token, cache, reference)
		if err != nil || !slices.Equal(checked, []string{want}) ||
			!strings.HasPrefix(want, digest+" ") {
			t.Errorf("%s: %s, checked %q, %v", reference, digest, checked, err)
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

// Nothing stands in for the check of the signature here. An image without a good one
// fails, and no part of it arrives.
func TestPullImageUnsigned(t *testing.T) {
	t.Parallel()

	for title, test := range map[string]struct {
		reference string
		gone      bool // The registry lists a signature, and answers 404 for it.
		want      string
	}{
		"unsigned":       {reference: latest, gone: false, want: "image-not-signed"},
		"lost signature": {reference: latest, gone: true, want: "image-not-signed"},
		"no such image":  {reference: "v9", gone: false, want: "image-not-found"},
	} {
		cache, site := t.TempDir(), privateSite(t)

		if test.gone {
			index := site.Registry.Tagged(privateRepo, latest)
			lost := site.Registry.Sign(t, index, []byte("lost")).Digest.String()
			site.Fail = func(req *http.Request) int {
				if strings.HasSuffix(req.URL.Path, lost) {
					return http.StatusNotFound
				}

				return 0
			}
		}

		token := port.NewSecretValue([]byte("hunter2"))

		_, err := imagePull{transport: site, verify: nil}.pull(
			t.Context(), token, cache, test.reference,
		)
		if err == nil || err.Error() != test.want {
			t.Errorf("%s: %v, want %s", title, err, test.want)
		}

		parts, err := filepath.Glob(filepath.Join(cache, "[bp]*", "*")) // blobs, partial
		if err != nil || len(parts) != 0 {
			t.Errorf("%s: the cache has %v: %v", title, parts, err)
		}
	}
}

// A failure is all in fixed words, so the whole text is compared.
func TestPullImageFailure(t *testing.T) {
	t.Parallel()

	const (
		unsigned, pull = "image-not-signed", "image-pull-failed: "
		damaged        = pull + "the transfer was interrupted or damaged"
		other          = pull + "the registry or the download failed"
	)

	site := privateSite(t)
	home := site.Realm
	full := &fs.PathError{Op: "write", Path: "hunter2", Err: syscall.ENOSPC}
	locked := &fs.PathError{Op: "open", Path: "hunter2", Err: fs.ErrPermission}

	//nolint:exhaustruct_v5 // A case names only what it changes.
	for title, test := range map[string]struct {
		realm, token, reference string
		status                  int
		check                   error // What the check of the signature says.
		want                    string
	}{
		"wrong token":   {token: "hunter3", want: "image-token-refused"},
		"no access":     {status: http.StatusForbidden, want: "image-token-refused"},
		"no such tag":   {reference: "v9", want: "image-not-found"},
		"outage":        {status: http.StatusInternalServerError, want: other},
		"other port":    {realm: "https://ghcr.io:8443/token", want: pull + registryhttp.ErrOrigin.Error()},
		"bad signature": {check: releasebundle.ErrSignature, want: unsigned},
		"many":          {check: vmimage.ErrTooManySignatures, want: unsigned},
		"no root": {
			check: fmt.Errorf("%w: %w", releasebundle.ErrTrustedRoot, full),
			want:  pull + "Sigstore's trusted root can't be loaded",
		},
		"silent":    {check: faults.ErrSilent, want: damaged},
		"damaged":   {check: vmimage.ErrMismatch, want: damaged},
		"disk full": {check: full, want: pull + "the disk is full"},
		"no cache":  {check: locked, want: pull + "the cache can't be used"},
		"unknown":   {check: net.ErrClosed, want: other},
	} {
		cache := t.TempDir()

		// The client's pauses between its attempts take no time in the bubble.
		synctest.Test(t, func(t *testing.T) {
			site.Realm = cmp.Or(test.realm, home)
			site.Fail = func(*http.Request) int { return test.status }

			_, err := imagePull{transport: site, verify: func(
				context.Context, string, [][]byte, string,
			) error {
				return test.check
			}}.pull(t.Context(), port.NewSecretValue([]byte(cmp.Or(test.token, "hunter2"))),
				cache, cmp.Or(test.reference, latest))
			if err == nil || err.Error() != test.want {
				t.Errorf("%s: %v, want %s", title, err, test.want)
			}
		})
	}
}

// A check that a cancel interrupts gives no digest, and the pull ends as canceled.
func TestPullImageEnded(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	digest, err := imagePull{transport: privateSite(t), verify: func(
		context.Context, string, [][]byte, string,
	) error {
		cancel()

		return releasebundle.ErrSignature
	}}.pull(ctx, port.NewSecretValue([]byte("hunter2")), t.TempDir(), latest)
	if digest != "" || !errors.Is(err, context.Canceled) {
		t.Errorf("ended: %q, %v", digest, err)
	}
}
