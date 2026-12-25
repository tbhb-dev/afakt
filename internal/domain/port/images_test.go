// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port_test

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/port"
)

func TestImageError(t *testing.T) {
	t.Parallel()

	for want, err := range map[string]*port.ImageError{
		"image-not-signed":                    {Kind: port.ErrImageUnsigned, Reason: ""},
		"image-pull-failed: the disk is full": {Kind: port.ErrImagePull, Reason: "the disk is full"},
	} {
		if err.Error() != want || !errors.Is(err, err.Kind) {
			t.Errorf("%v, want %s", err, want)
		}
	}
}
