// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package folders_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
)

// programData is the name of this folder in an error, and of its variable.
const programData = "ProgramData"

func TestHostConfigFiles(t *testing.T) {
	var driver folders.Resolver

	if !driver.AllowRelativeAssets() {
		t.Error("refuses a relative folder for the assets")
	}

	system, systemErr := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	user, userErr := windows.KnownFolderPath(windows.FOLDERID_RoamingAppData, 0)
	err := errors.Join(systemErr, userErr)
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv(programData, t.TempDir())

	for _, key := range []string{"APPDATA", "XDG_CONFIG_HOME", "XDG_CONFIG_DIRS"} {
		t.Setenv(key, t.TempDir())
	}

	for _, family := range []string{"afakt", "afakt-next"} {
		want := []string{
			filepath.Join(
				system,
				family,
				"config.toml",
			),
			filepath.Join(user, family, "config.toml"),
		}
		got, err := driver.HostConfigFiles(os.LookupEnv, family)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: got %q, %v, want %q", family, got, err, want)
		}
	}
}
