// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmimage_test

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
)

// A cache-only fetch sends no request. It succeeds only by a digest, without a check
// of signatures, and with each part that the digest leads to whole. A disk that fails
// and an ended context keep their own errors.
func TestImageCacheOnly(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(draw *rapid.T) {
		fix := newImageFixture(t)
		index := fix.registry.Tagged(imageRepo, "latest").Digest
		err := fix.image(t.Context(), t)

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		const byTag = ":latest"

		byIndex := "@" + index.String()
		asked := rapid.SampledFrom([]string{byIndex, "@" + fix.manifest.Digest.String(), byTag}).
			Draw(draw, "asked")
		fix.reference = fix.registry.Host() + "/" + imageRepo + asked
		fix.fetcher.CacheOnly = true
		fix.registry.Close() // A request would fail, with another error than these.

		harms := map[string]struct {
			do   func(part string) error
			want error
		}{
			"none": {func(string) error { return nil }, nil},
			"gone": {os.Remove, vmimage.ErrNotCached},
			"emptied": {func(part string) error {
				return errors.Join(os.Chmod(part, 0o600), os.WriteFile(part, nil, 0o600))
			}, vmimage.ErrNotCached},
			"unreadable": {func(part string) error {
				return errors.Join(os.Chmod(part, 0))
			}, fs.ErrPermission},
			"verified": {func(string) error {
				fix.checked(nil)

				return nil
			}, vmimage.ErrNotCached},
		}
		// The lock files of past downloads aren't parts of the image.
		parts := slices.DeleteFunc(fix.parts(t), func(part string) bool {
			return strings.HasSuffix(part, ".lock")
		})
		part := rapid.SampledFrom(parts).Draw(draw, "part")
		harm := rapid.SampledFrom(slices.Sorted(maps.Keys(harms))).Draw(draw, "harm")
		err = errors.Join(err, harms[harm].do(part))

		// The manifest's digest doesn't lead to the index.
		unused := asked != byIndex && filepath.Base(part) == index.Encoded()
		want := cacheOnlyWant(asked == byTag, harm, unused, harms[harm].want)

		// A tag never comes from the cache, so only a digest notices the end.
		if rapid.Bool().Draw(draw, "canceled") && asked != byTag {
			cancel()

			want = context.Canceled
		}

		got := fix.image(ctx, t)
		if err != nil || !errors.Is(got, want) {
			draw.Fatalf("%s, %s %s: %v, want %v (%v)", asked, harm, part, got, want, err)
		}
	})
}

// cacheOnlyWant is what a cache-only fetch returns after harm, which by itself leads
// to want. An unused part can't change the outcome, and root reads any file.
func cacheOnlyWant(byTag bool, harm string, unused bool, want error) error {
	switch {
	case byTag || harm == "verified":
		return vmimage.ErrNotCached
	case unused || harm == "unreadable" && os.Geteuid() == 0:
		return nil
	}

	return want
}
