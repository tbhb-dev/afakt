// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port

import (
	"context"

	"go.tbhb.dev/afakt/internal/domain/vmimage"
)

// VMImageStore reads the VM images on this machine.
type VMImageStore interface {
	// VMImages returns each image, and for each workload that uses one, its digest.
	VMImages(ctx context.Context) (images []vmimage.Image, uses []string, err error)
}
