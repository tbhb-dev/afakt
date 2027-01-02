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

func processors(image []string, workers ...string) error {
	return &workloads.ProcessorError{Image: image, Workers: workers}
}

func TestRefusedImageError(t *testing.T) {
	t.Parallel()

	for want, cause := range map[string]error{
		"tools: the image has amd64 and riscv64, and the workers have arm64": processors(
			[]string{"amd64", "riscv64"}, "arm64",
		),
		"tools: the image has no linux build, and the workers have amd64 and arm64": processors(
			nil, "amd64", "arm64",
		),
		"tools: image-token-missing": &workloads.ImageError{
			Kind: workloads.ErrNoImageToken, Reason: "",
		},
	} {
		err := &workloads.RefusedImageError{Image: "tools", Cause: cause}
		if err.Error() != want || !errors.Is(err, cause) {
			t.Errorf("%v, want %s", err, want)
		}
	}

	if !errors.Is(processors(nil), workloads.ErrImageProcessor) {
		t.Error("a ProcessorError isn't an ErrImageProcessor")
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
