// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"errors"
	"testing"

	workloads "go.tbhb.dev/afakt/internal/modules/workloads"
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
