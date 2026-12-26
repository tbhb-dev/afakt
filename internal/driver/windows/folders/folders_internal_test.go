// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build windows

package folders

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	_ "embed"

	"go.tbhb.dev/afakt/internal/driver/folders"
	"go.tbhb.dev/afakt/internal/driver/folders/folderstest"
)

func TestResolve(t *testing.T) {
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
	t.Setenv(folders.AssetsEnv, "")

	got, err := Resolver{}.Resolve(os.LookupEnv, "", true)
	want := folders.Folders{
		SystemConfig: filepath.Join(system, "config.toml"),
		UserConfig:   filepath.Join(user, "config.toml"),
		ServiceState: filepath.Join(system, "state"),
		ServiceLogs:  filepath.Join(system, "logs"),
		Assets:       local,
		State:        filepath.Join(local, "state"),
		Cache:        filepath.Join(local, "cache"),
		Logs:         filepath.Join(local, "logs"),
		Runtime:      "", Store: "",
	}
	if err != nil || got != want {
		t.Errorf("folders: got %+v, %v, want %+v", got, err, want)
	}

	// A service gets no folder of a user.
	got, err = Resolver{}.Resolve(os.LookupEnv, "", false)
	if err != nil || got != (folders.Folders{}) {
		t.Errorf("service: got %+v, %v", got, err)
	}
}

func TestLocal(t *testing.T) {
	t.Chdir(t.TempDir())

	workdir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	known, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	if err != nil {
		t.Fatal(err)
	}

	root, own := filepath.Join(known, "afakt"), filepath.Join(workdir, "own")

	for _, test := range []struct{ file, override, assets, state, logs string }{
		{"", "", root, filepath.Join(root, "state"), filepath.Join(root, "logs")},
		{own, "", own, filepath.Join(own, "local"), ""},
		{"file", "own", own, filepath.Join(own, "local"), ""},
	} {
		lookup := func(name string) (string, bool) { return test.override, name == folders.AssetsEnv }

		got, err := Resolver{}.Local(t.Context(), lookup, test.file)
		if err != nil || got.Assets != test.assets || got.State != test.state ||
			got.Logs != test.logs || got.Cache != filepath.Join(root, "cache") {
			t.Errorf("%+v: got %+v, %v", test, got, err)
		}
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
			var paths found
			err := paths.windowsFolders(func(id *windows.KNOWNFOLDERID, _ uint32) (string, error) {
				if id == failure.id {
					return "", os.ErrPermission
				}
				return t.TempDir(), nil
			})
			if !errors.Is(err, os.ErrPermission) || !strings.Contains(err.Error(), failure.name) ||
				paths.SystemConfig != "" {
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

		if out, err := exec.CommandContext(t.Context(), "icacls.exe", args...).
			CombinedOutput(); err != nil {
			t.Fatalf("icacls: %v: %s", err, out)
		}
	}
	acl(file, "/inheritance:r", "/grant:r", "*S-1-5-32-545:R")
	acl(root, "/deny", "*S-1-1-0:(RD)")
	defer acl(root, "/remove:d", "*S-1-1-0")

	if _, err := os.ReadDir(root); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("expected directory access denied, got %v", err)
	}

	data, err := os.ReadFile(file) // #nosec G304 -- The test wrote this file.
	if err != nil || string(data) != "port=41" {
		t.Fatalf("system file: %q, error %v", data, err)
	}
}

//go:embed testdata/matrix.txt
var matrix string

func TestFolderMatrix(t *testing.T) {
	t.Chdir(t.TempDir())

	names := map[string]string{}

	for id, name := range map[*windows.KNOWNFOLDERID]string{
		windows.FOLDERID_ProgramData:    "$PROGRAMDATA",
		windows.FOLDERID_RoamingAppData: "$ROAMING",
		windows.FOLDERID_LocalAppData:   "$LOCAL",
	} {
		path, err := windows.KnownFolderPath(id, 0)
		if err != nil {
			t.Fatal(err)
		}

		names[path] = name
	}

	folderstest.Matrix(t, Resolver{}, matrix, `C:\`, names)
}
