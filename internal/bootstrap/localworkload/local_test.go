// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package localworkload //nolint:testpackage // Give the download a registry that stands in.

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/releasebundle"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage/vmimagetest"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/files/host"
)

func privateFrom(site *vmimagetest.Private) vmimage.Private {
	var fetcher vmimage.Fetcher

	fetcher.Transport = site

	return private(fetcher)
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
		"unsigned":       {reference: "latest", gone: false, want: "image-not-signed"},
		"lost signature": {reference: "latest", gone: true, want: "image-not-signed"},
		"no such image":  {reference: "v9", gone: false, want: "image-not-found"},
	} {
		cache, site := t.TempDir(), vmimagetest.PrivateSite(t, runtime.GOARCH)

		if test.gone {
			index := site.Registry.Tagged(vmimagetest.PrivateRepo, "latest")
			lost := site.Registry.Sign(t, index, []byte("lost")).Digest.String()
			site.Fail = func(req *http.Request) int {
				if strings.HasSuffix(req.URL.Path, lost) {
					return http.StatusNotFound
				}

				return 0
			}
		}

		token := port.NewSecretValue([]byte(vmimagetest.PrivateToken))

		_, err := pull(t.Context(), privateFrom(site), token, cache, test.reference)
		if err == nil || err.Error() != test.want {
			t.Errorf("%s: %v, want %s", title, err, test.want)
		}

		parts, err := filepath.Glob(filepath.Join(cache, "[bp]*", "*")) // blobs, partial
		if err != nil || len(parts) != 0 {
			t.Errorf("%s: the cache has %v: %v", title, parts, err)
		}
	}
}

// The cleanup of the cache waits for the check. If a cancel interrupts it, there's no digest, and
// the pull ends as canceled.
func TestPullImageEnded(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	cache, images := t.TempDir(), privateFrom(vmimagetest.PrivateSite(t, runtime.GOARCH))
	images.Verify = func(context.Context, string, [][]byte, string) error {
		_, err := host.New().TryLock(filepath.Join(cache, "lock"), files.Exclusive)
		if !errors.Is(err, files.ErrLocked) {
			t.Errorf("the cache's lock: %v", err)
		}

		cancel()

		return releasebundle.ErrSignature
	}

	token := port.NewSecretValue([]byte(vmimagetest.PrivateToken))

	digest, err := pull(ctx, images, token, cache, "latest")
	if digest != "" || !errors.Is(err, context.Canceled) {
		t.Errorf("ended: %q, %v", digest, err)
	}
}
