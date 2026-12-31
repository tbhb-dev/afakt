// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmimage_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"oras.land/oras-go/v2/errdef"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmimage"
)

// ghcr.io can say for a while that what it has isn't there. What a manifest names
// gets more tries, and so does a tag that afakt publishes. Another reference that
// isn't there fails at once.
func TestImageNotFoundForAWhile(t *testing.T) {
	t.Parallel()

	fix := newImageFixture(t)
	index := fix.registry.Tagged(imageRepo, "latest")
	signature := fix.registry.Sign(t, index, []byte("bundle"))
	bundle := fix.registry.Put("", []byte("bundle"))
	fix.checked(nil)

	tag, layer := "/manifests/latest", fix.layer.Digest.String()

	for _, test := range []struct {
		missing       string // How the path of what's missing ends.
		published     bool
		misses, tries int
		want          error
	}{
		{tag, true, 1, 2, nil},
		{tag, true, 9, 7, errdef.ErrNotFound},
		{tag, false, 1, 1, errdef.ErrNotFound},
		{fix.manifest.Digest.String(), false, 1, 2, nil},
		{layer, false, 2, 3, nil},
		{layer, false, 9, 7, errdef.ErrNotFound},
		{signature.Digest.String(), false, 1, 2, nil},
		{bundle.Digest.String(), false, 1, 2, nil},
		{bundle.Digest.String(), false, 9, 7, vmimage.ErrSignatureGone},
	} {
		synctest.Test(t, func(t *testing.T) {
			asked, start := 0, time.Now()
			fix.fetcher.Cache, fix.fetcher.Published = t.TempDir(), test.published
			fix.fetcher.Transport = scripted{fix.registry, func(req *http.Request) string {
				if !strings.HasSuffix(req.URL.Path, test.missing) {
					return good
				}

				asked++
				if asked > test.misses {
					return good
				}

				return "404"
			}}

			err := fix.image(t.Context(), t)
			took := time.Since(start)
			// What the waits add up to after so many tries, each a quarter more or less.
			waits := map[int]time.Duration{3: 2 * time.Second, 7: 62 * time.Second}[test.tries]

			if !errors.Is(err, test.want) || asked != test.tries ||
				took < waits*3/4 || took > waits*5/4 {
				t.Errorf("%+v: %d tries in %s, %v", test, asked, took, err)
			}
		})
	}
}
