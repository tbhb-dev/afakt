// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	store "go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
	"go.tbhb.dev/afakt/internal/app/vmimage"
)

// VMImages manages the VM images of local workloads, on any system.
func VMImages() vmimage.Service {
	return vmimage.Service{Store: store.Store{Folder: assetsFolder}}
}

// assetsFolder is AFAKT_VM_ASSETS, or else a folder of the user's state.
func assetsFolder() (string, error) {
	if assets := os.Getenv("AFAKT_VM_ASSETS"); assets != "" {
		path, err := filepath.Abs(assets)

		return path, errors.Join(err)
	}

	base := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(base) {
		// HOME, or the profile folder on Windows.
		home, err := os.UserHomeDir()
		if err != nil || !filepath.IsAbs(home) {
			return "", fmt.Errorf("no absolute HOME or XDG_STATE_HOME: %w", os.ErrInvalid)
		}

		base = filepath.Join(home, ".local", "state")
	}

	return filepath.Join(base, "afakt", "workloads"), nil
}
