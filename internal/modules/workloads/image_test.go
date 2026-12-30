// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads_test

import (
	"errors"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

func TestImageError(t *testing.T) {
	t.Parallel()

	for want, err := range map[string]*workloads.ImageError{
		"image-not-signed": {Kind: workloads.ErrImageUnsigned, Reason: ""},
		"image-pull-failed: the disk is full": {
			Kind: workloads.ErrImagePull, Reason: "the disk is full",
		},
	} {
		if err.Error() != want || !errors.Is(err, err.Kind) {
			t.Errorf("%v, want %s", err, want)
		}
	}
}

// Safety: only a reference that names its content has a digest.
func TestImageDigest(t *testing.T) {
	t.Parallel()

	digest := "sha256:" + strings.Repeat("a", 64)

	got, pinned := workloads.ImageDigest("tools:1@" + digest)
	if !pinned || got != digest {
		t.Errorf("got %q, %t", got, pinned)
	}

	for _, reference := range []string{"", "tools:1", digest, "@" + digest, "tools@sha256:aa"} {
		got, pinned := workloads.ImageDigest(reference)
		if pinned || got != "" {
			t.Errorf("%q: got %q, %t", reference, got, pinned)
		}
	}
}
