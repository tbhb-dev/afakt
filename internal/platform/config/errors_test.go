// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/config"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
)

const noUserConfigEnv = "AFAKT_NO_USER_CONFIG"

var errNoFolders = errors.New("no folders")

// unresolved stands in for a driver that can't find the host's folders.
type unresolved struct{ resolver }

func (unresolved) Resolve(folders.Lookup, folders.Assets, bool) (folders.Folders, error) {
	var none folders.Folders

	return none, errNoFolders
}

func noEnv(string) (string, bool) { return "", false }

// only is an environment with one variable.
func only(name, value string) func(string) (string, bool) {
	return func(asked string) (string, bool) {
		if asked != name {
			return "", false
		}

		return value, true
	}
}

func TestSkipUserConfigRefused(t *testing.T) {
	t.Parallel()

	lookup := only(noUserConfigEnv, "maybe")
	settings := loader(nil, nil, false)

	_, err := settings.LoadFlags(nil, lookup, 8080)
	if !errors.Is(err, strconv.ErrSyntax) {
		t.Errorf("LoadFlags: %v", err)
	}

	_, err = settings.Local(t.Context(), lookup)
	if !errors.Is(err, strconv.ErrSyntax) {
		t.Errorf("Local: %v", err)
	}
}

func TestFoldersRefused(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")

	err := os.WriteFile(path, nil, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	var driver unresolved

	lookup := only(configEnv, path)

	_, err = config.Loader{Folders: driver}.LoadFlags(nil, lookup, 8080)
	if !errors.Is(err, errNoFolders) {
		t.Errorf("LoadFlags: %v", err)
	}
}

// A system that keeps the name of a removed folder has nothing to check here.
func TestRemovedWorkingDirectory(t *testing.T) {
	gone := filepath.Join(t.TempDir(), "gone")

	err := os.Mkdir(gone, 0o700)
	if err != nil {
		t.Fatal(err)
	}

	t.Chdir(gone)

	err = os.Remove(gone)
	if err != nil {
		t.Skip("this system keeps the working directory:", err)
	}

	_, failed := os.Getwd()
	if failed == nil {
		t.Skip("this system still names a removed working directory")
	}

	lookup := only(noUserConfigEnv, "true")

	_, err = loader(nil, nil, false).LoadFlags(nil, lookup, 8080)
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("LoadFlags: %v", err)
	}
}

func TestPostgresURLRefused(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")

	err := os.WriteFile(path, nil, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	lookup := only(configEnv, path)

	for _, value := range []string{"mysql://localhost", "postgres://localhost?password=private"} {
		_, err := loader(nil, nil, false).LoadFlags(
			map[string]string{"postgres-url": value}, lookup, 8080,
		)
		if err == nil {
			t.Errorf("%s: accepted", value)
		}
	}
}

func TestEmptyStorageTable(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")

	err := os.WriteFile(path, []byte("[storage]\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	lookup := only(configEnv, path)

	got, err := loader(nil, nil, false).LoadFlags(nil, lookup, 8080)
	if err != nil || got.Folders.Assets != "" {
		t.Errorf("got the assets %q, %v", got.Folders.Assets, err)
	}
}

// The folders of this system, with the operator's own folder for the assets.
func TestLocalFolders(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	assets := filepath.Join(home, "assets")
	env := map[string]string{homeEnv: home, assetsEnv: assets}
	lookup := func(name string) (string, bool) { return env[name], env[name] != "" }

	local, err := config.LocalFolders(t.Context(), lookup)
	if err != nil || local.Assets != assets {
		t.Fatalf("LocalFolders: %+v, %v", local, err)
	}

	managed, err := config.ManagedFolders(t.Context(), lookup)
	if err != nil || filepath.Base(managed.State) != "managed" || managed.Assets != assets {
		t.Errorf("ManagedFolders: %+v, %v", managed, err)
	}
}
