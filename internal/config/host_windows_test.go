// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestWindowsFolders(t *testing.T) {
	known := func(id *windows.KNOWNFOLDERID) string {
		t.Helper()

		path, err := windows.KnownFolderPath(id, 0)
		if err != nil {
			t.Fatal(err)
		}

		return filepath.Join(path, "afakt")
	}
	system := known(windows.FOLDERID_ProgramData)
	user := known(windows.FOLDERID_RoamingAppData)
	local := known(windows.FOLDERID_LocalAppData)

	for _, key := range []string{
		"XDG_CONFIG_HOME", "XDG_CONFIG_DIRS", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME",
		"XDG_RUNTIME_DIR", "LOCALAPPDATA", "ProgramData", "HOME",
	} {
		t.Setenv(key, t.TempDir())
	}

	t.Setenv("APPDATA", "")
	checkWindowsFiles(t, system, user)

	service, err := WindowsServiceFolders()
	wantService := ServiceFolders{
		Config: filepath.Join(system, "config.toml"),
		State:  filepath.Join(system, "state"),
		Logs:   filepath.Join(system, "logs"),
	}
	if err != nil || service != wantService {
		t.Errorf("service folders: got %+v, %v, want %+v", service, err, wantService)
	}

	want := LocalFolders{
		Assets: local,
		State:  filepath.Join(local, "state"),
		Cache:  filepath.Join(local, "cache"),
		Logs:   filepath.Join(local, "logs"),
	}
	var cfg Config

	got, err := cfg.WindowsLocalFolders()
	if err != nil || got != want {
		t.Errorf("local folders: got %+v, %v, want %+v", got, err, want)
	}
}

func TestWindowsAssetsOverride(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "replacement.toml")
	assets := filepath.Join(root, "disks")
	body := "[storage]\nassets='" + assets + "'"

	err := os.WriteFile(path, []byte(body), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	lookup := func(name string) (string, bool) { return path, name == configEnv }

	cfg, err := LoadFlags(nil, lookup, 8080, io.Discard)
	if err != nil {
		t.Fatal(err)
	}

	got, err := cfg.WindowsLocalFolders()
	if err != nil || got.Assets != assets {
		t.Errorf("assets: got %q, %v, want %q", got.Assets, err, assets)
	}
}

func checkWindowsFiles(t *testing.T, system, user string) {
	t.Helper()

	// Redirect only the reads so the test never writes to the actual profile.
	paths := []string{filepath.Join(system, "config.toml"), filepath.Join(user, "config.toml")}
	bodies := []string{"port=41", "port=42"}
	var cfg Config

	count := 0
	err := readWindowsHost(func(path, source string, committed bool) error {
		if count >= len(paths) || path != paths[count] {
			t.Fatalf("unexpected file %d: %s", count, path)
		}

		file := filepath.Join(t.TempDir(), "config.toml")
		if err := os.WriteFile(file, []byte(bodies[count]), 0o600); err != nil {
			t.Fatal(err)
		}

		count++

		return cfg.read(file, source, committed)
	})
	if err != nil || count != len(paths) || cfg.Port != 42 {
		t.Fatalf("read %d files, port %d, error %v", count, cfg.Port, err)
	}
}
