// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

// Folders preserves the existing Windows configuration search.
func (*Config) Folders(lookup func(string) (string, bool)) (Folders, error) {
	return configFiles(lookup), nil
}
