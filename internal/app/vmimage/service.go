// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package vmimage manages the VM images on this machine.
package vmimage

import (
	"context"
	"fmt"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/vmimage"
)

// Service is what commands know about VM images.
type Service struct{ Store port.VMImageStore }

// List returns every image, the newest first.
func (s Service) List(ctx context.Context) ([]vmimage.Image, error) {
	images, uses, err := s.Store.VMImages(ctx)
	if err != nil {
		return nil, fmt.Errorf("read VM images: %w", err)
	}

	return vmimage.Catalog(images, uses), nil
}
