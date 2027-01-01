// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import "go.tbhb.dev/afakt/internal/platform/osdrivers/folders"

// assetsEnv names the variable with the operator's own folder for the assets.
const assetsEnv = "AFAKT_STORAGE_ASSETS"

// CheckSocket refuses a path that's too long for a Unix socket on this system.
func CheckSocket(path string) error {
	return folders.CheckSocket(path)
}
