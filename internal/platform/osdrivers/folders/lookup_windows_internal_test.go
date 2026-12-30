// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build windows

package folders

import (
	"errors"
	"os"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// programData is the name of this folder in an error.
const programData = "ProgramData"

func TestKnownFolderFailure(t *testing.T) {
	t.Parallel()

	for _, failure := range []struct {
		id   *windows.KNOWNFOLDERID
		name string
	}{
		{windows.FOLDERID_ProgramData, programData},
		{windows.FOLDERID_RoamingAppData, "RoamingAppData"},
		{windows.FOLDERID_LocalAppData, "LocalAppData"},
	} {
		t.Run(failure.name, func(t *testing.T) {
			t.Parallel()

			var paths found

			err := paths.windowsFolders(func(id *windows.KNOWNFOLDERID, _ uint32) (string, error) {
				if id == failure.id {
					return "", os.ErrPermission
				}

				return t.TempDir(), nil
			}, true)
			if !errors.Is(err, os.ErrPermission) || !strings.Contains(err.Error(), failure.name) ||
				paths.SystemConfig != "" {
				t.Fatalf("failed lookup: folders %+v, error %v", paths, err)
			}
		})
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
		}, "afakt")
		if got != nil || !errors.Is(err, os.ErrPermission) || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: got %q, %v", name, got, err)
		}
	}
}

func TestStoreLookup(t *testing.T) {
	t.Parallel()

	var paths found

	missing := func(*windows.KNOWNFOLDERID, uint32) (string, error) {
		return "", os.ErrNotExist
	}

	err := paths.windowsFolders(missing, false)
	if err != nil || paths.Store != "" {
		t.Fatalf("no user profile: store %q, error %v", paths.Store, err)
	}

	known := func(id *windows.KNOWNFOLDERID, _ uint32) (string, error) {
		if id != windows.FOLDERID_LocalAppData || paths.Store != "" {
			t.Fatal("lookup beyond what the database needs")
		}

		return `C:\local`, nil
	}

	for range 2 {
		err := paths.windowsFolders(known, false)
		if err != nil || paths.Store != `C:\local\afakt\server` {
			t.Fatalf("store %q, error %v", paths.Store, err)
		}
	}
}
