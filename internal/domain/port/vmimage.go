// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port

import (
	"context"

	"go.tbhb.dev/afakt/internal/domain/vmimage"
)

// VMImageStore reads the VM images on this machine.
type VMImageStore interface {
	// VMImages returns the images and their uses. It fails only when it can't
	// list the images at all.
	VMImages(ctx context.Context) (vmimage.Inventory, error)
}
