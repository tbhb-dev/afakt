// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config_test

import "testing"

const macUserDir = "Library/Application Support/dev.afakt"

func TestLoadFlagsUserConfig(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)

	testLoadFlagsUserConfig(t, root, macUserDir)
}

func hostFiles(t *testing.T, write func(string, string), _ map[string]string) []string {
	t.Helper()

	write("system/afakt/config.toml", "invalid")
	write("user/afakt/config.toml", "invalid")

	return []string{macUserDir + "/config.toml"}
}
