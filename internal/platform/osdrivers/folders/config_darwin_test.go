// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package folders_test

import (
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
)

func TestHostConfigFiles(t *testing.T) {
	t.Parallel()

	var driver folders.Resolver

	if !driver.AllowRelativeAssets() {
		t.Error("refuses a relative folder for the assets")
	}

	for _, family := range []string{"afakt", "afakt-next"} {
		file := "/Library/Application Support/dev." + family + "/config.toml"
		for home, want := range map[string][]string{
			"/home": {file, "/home" + file}, relativeDir: {file}, "": {file},
		} {
			got, err := driver.HostConfigFiles(func(name string) (string, bool) {
				return home, name == homeEnv
			}, family)
			if !slices.Equal(got, want) || err != nil {
				t.Errorf("%s, home %q: got %q, %v, want %q", family, home, got, err, want)
			}
		}
	}
}
