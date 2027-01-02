// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import (
	"fmt"
	"os"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
)

// assetsEnv names the variable with the operator's own folder for the assets.
const assetsEnv = "AFAKT_STORAGE_ASSETS"

// CheckSocket refuses a path that's too long for a Unix socket on this system.
func CheckSocket(path string) error {
	return folders.CheckSocket(path)
}

// CheckModelSocket refuses a path that can't be the server's socket for
// supervisors. It only looks at the path, and creates nothing.
func CheckModelSocket(path string) error {
	if path == "" {
		return fmt.Errorf("link.sock needs an absolute path for AFAKT_STORAGE_ASSETS: %w",
			os.ErrInvalid)
	}

	err := CheckSocket(path)
	if err != nil {
		return fmt.Errorf("%w: set AFAKT_STORAGE_ASSETS to a shorter absolute path, "+
			"or use a shorter HOME", err)
	}

	return nil
}
