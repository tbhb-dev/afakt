// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build windows

package folders

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// programData is the name of this folder in an error, and of its variable.
const programData = "ProgramData"

func TestHostConfigFiles(t *testing.T) {
	var driver Resolver

	if !driver.AllowRelativeAssets() {
		t.Error("refuses a relative folder for the assets")
	}

	system, systemErr := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	user, userErr := windows.KnownFolderPath(windows.FOLDERID_RoamingAppData, 0)
	want := []string{
		filepath.Join(system, "afakt", "config.toml"), filepath.Join(user, "afakt", "config.toml"),
	}

	t.Setenv(programData, t.TempDir())

	for _, key := range []string{"APPDATA", "XDG_CONFIG_HOME", "XDG_CONFIG_DIRS"} {
		t.Setenv(key, t.TempDir())
	}

	got, err := driver.HostConfigFiles(os.LookupEnv)

	err = errors.Join(systemErr, userErr, err)
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("got %q, %v, want %q", got, err, want)
	}
}

func TestUnknownConfigFolder(t *testing.T) {
	t.Parallel()

	for name, missing := range map[string]*windows.KNOWNFOLDERID{
		programData:      windows.FOLDERID_ProgramData,
		"RoamingAppData": windows.FOLDERID_RoamingAppData,
	} {
		got, err := configFiles(func(id *windows.KNOWNFOLDERID, _ uint32) (string, error) {
			if id == missing {
				return "", os.ErrPermission
			}

			return `C:\folder`, nil
		})
		if got != nil || !errors.Is(err, os.ErrPermission) || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: got %q, %v", name, got, err)
		}
	}
}
