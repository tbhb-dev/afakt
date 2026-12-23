// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	store "go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
	"go.tbhb.dev/afakt/internal/app/vmimage"
	"go.tbhb.dev/afakt/internal/config"
)

// VMImages manages the VM images of local workloads, on any system.
func VMImages() vmimage.Service {
	return vmimage.Service{Store: store.Store{Folder: assetsFolder}}
}

// assetsFolder is the workloads folder of the resolved configuration. Workload
// commands and VM image commands both get theirs here.
func assetsFolder() (string, error) {
	// No port or flag matters here.
	cfg, err := config.LoadFlags(nil, os.LookupEnv, 0, io.Discard)
	if err != nil {
		return "", errors.Join(err)
	}

	if cfg.Folders.Assets == "" {
		return "", fmt.Errorf("no workloads folder: set AFAKT_VM_ASSETS or HOME: %w", os.ErrInvalid)
	}

	path, err := filepath.Abs(cfg.Folders.Assets)

	return path, errors.Join(err)
}
