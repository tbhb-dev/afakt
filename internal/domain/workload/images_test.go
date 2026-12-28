// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

func TestImageError(t *testing.T) {
	t.Parallel()

	for want, err := range map[string]*workload.ImageError{
		"image-not-signed": {Kind: workload.ErrImageUnsigned, Reason: ""},
		"image-pull-failed: the disk is full": {
			Kind: workload.ErrImagePull, Reason: "the disk is full",
		},
	} {
		if err.Error() != want || !errors.Is(err, err.Kind) {
			t.Errorf("%v, want %s", err, want)
		}
	}
}
