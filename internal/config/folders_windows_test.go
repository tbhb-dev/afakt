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

	var cfg Config

	got, err := cfg.Folders(nil)
	want := Folders{
		SystemConfig: filepath.Join(system, "config.toml"),
		UserConfig:   filepath.Join(user, "config.toml"),
		ServiceState: filepath.Join(system, "state"),
		ServiceLogs:  filepath.Join(system, "logs"),
		Assets:       local,
		State:        filepath.Join(local, "state"),
		Cache:        filepath.Join(local, "cache"),
		Logs:         filepath.Join(local, "logs"),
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

	lookup := func(name string) (string, bool) { return path, name == configEnv }

	cfg, err := LoadFlags(nil, lookup, 8080, io.Discard)
	if err != nil {
		t.Fatal(err)
	}

	got, err := cfg.Folders(nil)
	if err != nil || got.Assets != assets {
		t.Errorf("assets: got %q, %v, want %q", got.Assets, err, assets)
	}
}

func TestKnownFolderFailure(t *testing.T) {
	var cfg Config

	t.Chdir(t.TempDir())
	if err := os.Mkdir("afakt", 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile("afakt/config.toml", []byte("port=42"), 0o600); err != nil {
		t.Fatal(err)
	}

	err := cfg.readHost(cfg.windowsFolders(func(*windows.KNOWNFOLDERID, uint32) (string, error) {
		return "", os.ErrPermission
	}))
	if err == nil || !errors.Is(err, os.ErrPermission) || !strings.Contains(err.Error(), "ProgramData") || cfg.Port != 0 {
		t.Fatalf("failed lookup: port %d, error %v", cfg.Port, err)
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

	paths := Folders{SystemConfig: file, UserConfig: filepath.Join(t.TempDir(), "config.toml")}
	if err := cfg.readHost(paths, nil); err != nil || cfg.Port != 41 {
		t.Fatalf("system file: port %d, error %v", cfg.Port, err)
	}

	if err := os.WriteFile(paths.UserConfig, []byte("port=42"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := cfg.readHost(paths, nil); err != nil || cfg.Port != 42 {
		t.Fatalf("user override: port %d, error %v", cfg.Port, err)
	}
}

func TestProfilePermissions(t *testing.T) {
	var cfg Config

	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}

	if user == nil || user.User.Sid == nil {
		t.Fatal("missing profile owner")
		return
	}

	// Windows can render a numeric SID as an alias such as LA.
	expected, err := windows.SecurityDescriptorFromString(
		"D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;" + user.User.Sid.String() + ")")
	if err != nil || expected == nil {
		t.Fatalf("expected profile permissions: %v", err)
	}

	want := expected.String()

	paths, err := cfg.windowsFolders(func(*windows.KNOWNFOLDERID, uint32) (string, error) {
		return t.TempDir(), nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := paths.CreateUserDirs(); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{filepath.Dir(paths.UserConfig), paths.Assets, paths.State, paths.Logs, paths.Cache} {
		sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
		if err != nil {
			t.Fatal(err)
		}

		if sd == nil {
			t.Fatal("missing security descriptor")
		}

		if got := sd.String(); got != want {
			t.Errorf("permissions on %s: got %s, want %s", path, got, want)
		}
	}
}

func TestProfilePath(t *testing.T) {
	suffix := strings.Repeat(`\profile`, 40)
	for path, want := range map[string]string{
		`C:\Users`:       `\\?\C:\Users`,
		`\\server\share`: `\\?\UNC\server\share`,
		`\\?\C:\Users`:   `\\?\C:\Users`,
	} {
		if got := profilePath(path + suffix); got != want+suffix {
			t.Errorf("profilePath(%q) = %q, want %q", path+suffix, got, want+suffix)
		}
	}
}
