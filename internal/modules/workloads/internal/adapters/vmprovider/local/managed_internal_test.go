// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package local

import (
	"context"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
)

func TestServerOpenPassesVMImage(t *testing.T) {
	t.Parallel()

	const vmPath = "/var/tmp/vm-image-next-r2/out/next-amd64.tar"

	server := Server{
		Folders: func(context.Context) (folders.Folders, error) {
			var paths folders.Folders

			paths.State = t.TempDir()

			return paths, nil
		},
		Free:    nil,
		VMImage: vmPath,
	}

	provider, err := server.open(t.Context())
	if err != nil {
		t.Fatalf("open() err = %v", err)
	}

	if provider.VMImage != vmPath {
		t.Fatalf("provider.VMImage = %q, want %q", provider.VMImage, vmPath)
	}
}
