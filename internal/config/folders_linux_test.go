// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config_test

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/config"
)

const relativeDir = "relative"

func requireOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func loadLinux(t *testing.T, env map[string]string) config.Config {
	t.Helper()

	lookup := func(name string) (string, bool) {
		value, ok := env[name]

		return value, ok
	}

	cfg, err := config.LoadFlags(nil, lookup, 8080, io.Discard)
	requireOK(t, err)

	return cfg
}

func TestLinuxFolders(t *testing.T) {
	t.Chdir(t.TempDir())

	env := map[string]string{
		homeEnv: "/home/user", "AFAKT_NO_USER_CONFIG": enabled,
		"XDG_DATA_HOME": relativeDir, "XDG_STATE_HOME": relativeDir,
		"XDG_CACHE_HOME": relativeDir, "XDG_RUNTIME_DIR": relativeDir,
	}

	want := config.Folders{
		SystemConfig: "", UserConfig: "", ServiceState: "", ServiceLogs: "",
		Assets: "/home/user/.local/share/afakt/workloads",
		State:  "/home/user/.local/state/afakt", Logs: "/home/user/.local/state/afakt",
		Cache: "/home/user/.cache/afakt", Store: "", Link: "",
		Runtime: "/home/user/.local/state/afakt/run", RuntimeFallback: true,
	}

	cfg := loadLinux(t, env)
	if cfg.Folders != want || cfg.Server.Socket != "" {
		t.Errorf("relative paths: got %+v, want %+v without a socket", cfg, want)
	}

	env["XDG_DATA_HOME"], env["XDG_STATE_HOME"] = "/data", "/state"
	env["XDG_CACHE_HOME"], env["XDG_RUNTIME_DIR"] = "/cache", "/runtime"

	want = config.Folders{
		SystemConfig: "", UserConfig: "", ServiceState: "", ServiceLogs: "",
		Assets: "/data/afakt/workloads", State: "/state/afakt", Logs: "/state/afakt",
		Cache: "/cache/afakt", Runtime: "/runtime/afakt", RuntimeFallback: false,
		Store: "", Link: "",
	}
	if got := loadLinux(t, env).Folders; got != want {
		t.Errorf("absolute paths: got %+v, want %+v", got, want)
	}

	env["STATE_DIRECTORY"] = "/unit/state:/other"
	env["LOGS_DIRECTORY"], env["RUNTIME_DIRECTORY"] = "/unit/logs", "/unit/run"

	want.State, want.Store, want.Logs, want.Runtime = "/unit/state", "/unit/state", "/unit/logs", "/unit/run"
	if got := loadLinux(t, env).Folders; got != want {
		t.Errorf("unit: got %+v, want %+v", got, want)
	}
}

func TestLinuxSystemFiles(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)

	write := func(dir, body string) string {
		t.Helper()

		base := filepath.Join(root, dir)
		path := filepath.Join(base, "afakt", "config.toml")

		requireOK(t, os.MkdirAll(filepath.Dir(path), 0o700))
		requireOK(t, os.WriteFile(path, []byte(body), 0o600))

		return base
	}

	first := write("first", "port=1")
	last := write("last", "port=2\ntemporal_namespace='last'")
	write(relativeDir, "invalid")

	env := map[string]string{
		homeEnv: root, configHome: relativeDir, configDirs: "relative:" + first + ":" + last,
	}

	got := loadLinux(t, env)
	if got.Port != 1 || got.Source != filepath.Join(first, "afakt/config.toml") ||
		got.TemporalNamespace != "last" {
		t.Errorf("system merge: %+v", got)
	}

	write(".config", "port=3")

	if got := loadLinux(t, env); got.Port != 3 {
		t.Errorf("user fallback: %+v", got)
	}

	path := filepath.Join(write("custom", "[storage]\nassets='/custom'"), "afakt/config.toml")
	env[configEnv], env["STATE_DIRECTORY"] = path, "/unit"

	got = loadLinux(t, env)
	if got.Port != 8080 || got.Folders.Assets != "/custom" || got.Folders.Store != "/custom/run" {
		t.Errorf("replacement: %+v", got)
	}

	env["AFAKT_STORAGE_ASSETS"] = "/override"

	got = loadLinux(t, env)
	if got.Folders.Assets != "/override" || got.Folders.Store != "/override/run" {
		t.Errorf("environment: %+v", got)
	}
}

//nolint:paralleltest // Captures the process's standard error.
func TestLinuxRuntime(t *testing.T) {
	state, err := os.MkdirTemp("/tmp", "afakt-") //nolint:usetesting // Short socket path.
	requireOK(t, err)

	defer func() { _ = os.RemoveAll(state) }()

	env := map[string]string{"STATE_DIRECTORY": state, "AFAKT_NO_USER_CONFIG": "1"}

	folders := loadLinux(t, env).Folders
	if folders.State != state || folders.Logs != state || folders.Store != state {
		t.Fatalf("state only: %+v", folders)
	}

	warnings, err := os.CreateTemp(t.TempDir(), "warnings")
	requireOK(t, err)

	original := os.Stderr

	os.Stderr = warnings
	defer func() { os.Stderr = original; _ = warnings.Close() }()

	requireOK(t, os.Chmod(state, 0o755)) // #nosec G302 -- Exercise the permission repair.

	for range 2 {
		path, err := folders.SocketPath("control")
		requireOK(t, err)

		if path != filepath.Join(state, "run", "control") {
			t.Fatalf("unexpected socket %q", path)
		}
	}

	data, err := os.ReadFile(warnings.Name())
	requireOK(t, err)

	if strings.Count(string(data), "0700") != 1 ||
		strings.Count(string(data), "XDG_RUNTIME_DIR") != 1 {
		t.Errorf("warnings: %q", data)
	}

	info, err := os.Stat(folders.Runtime)
	requireOK(t, err)

	if info == nil || info.Mode().Perm() != 0o700 {
		t.Errorf("runtime permissions: %v", info)
	}
}

func TestLinuxSocketLimit(t *testing.T) {
	t.Parallel()
	server := loadLinux(t, nil).Server
	server.Socket = "/" + strings.Repeat("é", 53)
	requireOK(t, server.Validate())
	server.Socket += "x"

	err := server.Validate()
	if err == nil || !strings.Contains(err.Error(), "107 bytes") {
		t.Errorf("long socket: %v", err)
	}
}
