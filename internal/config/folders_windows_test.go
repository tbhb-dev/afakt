// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
	t.Setenv("AFAKT_STORAGE_ASSETS", "")

	got, err := ResolveFolders(os.LookupEnv, "")
	want := Folders{
		SystemConfig: filepath.Join(system, "config.toml"),
		UserConfig:   filepath.Join(user, "config.toml"),
		ServiceState: filepath.Join(system, "state"),
		ServiceLogs:  filepath.Join(system, "logs"),
		Assets:       local,
		State:        filepath.Join(local, "state"),
		Cache:        filepath.Join(local, "cache"),
		Logs:         filepath.Join(local, "logs"),
		Runtime:      "", Store: "", Link: "", RuntimeFallback: false,
	}
	if err != nil || got != want {
		t.Errorf("folders: got %+v, %v, want %+v", got, err, want)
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

	lookup := func(name string) (string, bool) {
		if name == configEnv {
			return path, true
		}

		return "", false
	}

	cfg, err := LoadFlags(nil, lookup, 8080, io.Discard)
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Folders.Assets != assets {
		t.Errorf("assets: got %q, want %q", cfg.Folders.Assets, assets)
	}
}

func TestKnownFolderFailure(t *testing.T) {
	for _, failure := range []struct {
		id   *windows.KNOWNFOLDERID
		name string
	}{
		{windows.FOLDERID_ProgramData, "ProgramData"},
		{windows.FOLDERID_RoamingAppData, "RoamingAppData"},
		{windows.FOLDERID_LocalAppData, "LocalAppData"},
	} {
		t.Run(failure.name, func(t *testing.T) {
			var paths Folders
			err := paths.windowsFolders(func(id *windows.KNOWNFOLDERID, _ uint32) (string, error) {
				if id == failure.id {
					return "", os.ErrPermission
				}
				return t.TempDir(), nil
			}, true)
			if !errors.Is(err, os.ErrPermission) || !strings.Contains(err.Error(), failure.name) || paths.SystemConfig != "" {
				t.Fatalf("failed lookup: folders %+v, error %v", paths, err)
			}
		})
	}
}

func TestLockedServiceDirectory(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "config.toml")
	if err := os.WriteFile(file, []byte("port=41"), 0o600); err != nil {
		t.Fatal(err)
	}

	acl := func(args ...string) {
		t.Helper()

		if out, err := exec.CommandContext(t.Context(), "icacls.exe", args...).CombinedOutput(); err != nil {
			t.Fatalf("icacls: %v: %s", err, out)
		}
	}
	acl(file, "/inheritance:r", "/grant:r", "*S-1-5-32-545:R")
	acl(root, "/deny", "*S-1-1-0:(RD)")
	defer acl(root, "/remove:d", "*S-1-1-0")

	if _, err := os.ReadDir(root); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("expected directory access denied, got %v", err)
	}

	var cfg Config

	paths := Folders{
		SystemConfig: file, UserConfig: filepath.Join(t.TempDir(), "config.toml"),
		ServiceState: "", ServiceLogs: "", Assets: "", State: "", Logs: "", Cache: "",
		Runtime: "", Store: "", Link: "", RuntimeFallback: false,
	}
	if err := cfg.readHost(paths); err != nil || cfg.Port != 41 {
		t.Fatalf("system file: port %d, error %v", cfg.Port, err)
	}

	if err := os.WriteFile(paths.UserConfig, []byte("port=42"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := cfg.readHost(paths); err != nil || cfg.Port != 42 {
		t.Fatalf("user override: port %d, error %v", cfg.Port, err)
	}
}
