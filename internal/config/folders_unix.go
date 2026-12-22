// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !darwin

package config

// PlatformSettings holds file keys specific to this operating system.
type PlatformSettings struct{}

// Folders preserves the existing configuration search outside macOS.
func (*Config) Folders(lookup func(string) (string, bool)) (Folders, error) {
	return XDGConfigFiles(lookup), nil
}
