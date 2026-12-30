// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package folders_test

import (
	"errors"
	"os"
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
)

func TestHostConfigFiles(t *testing.T) {
	t.Parallel()

	const file = "/Library/Application Support/dev.afakt/config.toml"

	var driver folders.Resolver

	if !driver.AllowRelativeAssets() {
		t.Error("refuses a relative folder for the assets")
	}

	for home, want := range map[string][]string{
		"/home": {file, "/home" + file}, relativeDir: nil, "": nil,
	} {
		got, err := driver.HostConfigFiles(func(name string) (string, bool) {
			return home, name == homeEnv
		})
		if !slices.Equal(got, want) || errors.Is(err, os.ErrInvalid) != (want == nil) {
			t.Errorf("home %q: got %q, %v, want %q", home, got, err, want)
		}
	}
}
