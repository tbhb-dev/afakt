// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config_test

import "testing"

func TestLoadFlagsUserConfig(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)

	testLoadFlagsUserConfig(t, root, "afakt")
}

func hostFiles(_ *testing.T, _ func(string, string), _ map[string]string) []string {
	return []string{"system/afakt/config.toml", "user/afakt/config.toml"}
}
