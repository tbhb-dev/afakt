// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmimage_test

import (
	"errors"
	"regexp"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmimage"
)

func TestPinned(t *testing.T) {
	t.Parallel()

	// Each name gets its own repository, and never one whose name only ends alike.
	for _, target := range []string{"amd64", "arm64", "hyperv-amd64"} {
		want := regexp.MustCompile(
			"^ghcr[.]io/tbhb-dev/afakt-vm-base-" + target + "@sha256:[0-9a-f]{64}$",
		)

		got, err := vmimage.Pinned(target)
		if err != nil || !want.MatchString(got) {
			t.Errorf("%s: %q, %v", target, got, err)
		}
	}

	// Windows on arm64 asks for hyperv-arm64.
	for _, target := range []string{"riscv64", "hyperv-arm64"} {
		got, err := vmimage.Pinned(target)
		if !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("%s: %q, %v", target, got, err)
		}
	}
}
