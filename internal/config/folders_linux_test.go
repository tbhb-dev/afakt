// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config_test

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/config"
)

func loadLinux(t *testing.T, env environment) config.Config {
	t.Helper()

	cfg, err := config.LoadFlags(nil, env.lookup, 8080, io.Discard)
	if err != nil {
		t.Fatal(err)
	}

	return cfg
}

func TestLinuxFolders(t *testing.T) {
	t.Parallel()

	env := environment{"HOME": "/home/user"}
	for _, key := range []string{"XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME", "XDG_RUNTIME_DIR"} {
		env[key] = "."
	}

	const state = "/home/user/.local/state/afakt"

	want := config.Folders{
		Assets: "/home/user/.local/share/afakt/workloads", State: state, Logs: state,
		Cache: "/home/user/.cache/afakt", Store: "", Runtime: state + "/run",
	}
	if got := config.ResolveFolders(env.lookup, "", io.Discard); got != want {
		t.Errorf("relative paths: got %+v, want %+v", got, want)
	}

	env["XDG_DATA_HOME"], env["XDG_STATE_HOME"] = "/data", "/state"
	env["XDG_CACHE_HOME"], env["XDG_RUNTIME_DIR"] = "/cache", "/runtime"

	want = config.Folders{
		Assets: "/data/afakt/workloads", State: "/state/afakt", Logs: "/state/afakt",
		Cache: "/cache/afakt", Runtime: "/runtime/afakt", Store: "",
	}
	if got := config.ResolveFolders(env.lookup, "", io.Discard); got != want {
		t.Errorf("absolute paths: got %+v, want %+v", got, want)
	}

	env["STATE_DIRECTORY"] = "/unit/state:/other"
	env["LOGS_DIRECTORY"], env["RUNTIME_DIRECTORY"] = "/unit/logs", "/unit/run"

	want.State, want.Store, want.Logs, want.Runtime = "/unit/state", "/unit/state", "/unit/logs", "/unit/run"
	if got := config.ResolveFolders(env.lookup, "", io.Discard); got != want {
		t.Errorf("unit: got %+v, want %+v", got, want)
	}
}

func TestLinuxSystemFiles(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)

	write := fileWriter(t, root)
	first := filepath.Join(root, "first")

	write("first/afakt/config.toml", "port=1")
	write("last/afakt/config.toml", "port=2\ntemporal_namespace='last'")
	write("relative/afakt/config.toml", "invalid")

	env := environment{
		"HOME": root, configHome: "relative",
		configDirs: "relative:" + first + ":" + filepath.Join(root, "last"),
	}

	got := loadLinux(t, env)
	if got.Port != 1 || got.Source != filepath.Join(first, "afakt/config.toml") ||
		got.TemporalNamespace != "last" {
		t.Errorf("system merge: %+v", got)
	}

	write(".config/afakt/config.toml", "port=3")

	if got := loadLinux(t, env); got.Port != 3 {
		t.Errorf("user fallback: %+v", got)
	}

	write("config.toml", "[storage]\nassets='/custom'")

	env[configEnv], env["STATE_DIRECTORY"] = filepath.Join(root, "config.toml"), "/unit"

	got = loadLinux(t, env)
	if got.Port != 8080 || got.Folders.Assets != "/custom" || got.Folders.Store != "/custom/run" {
		t.Errorf("replacement: %+v", got)
	}

	env["AFAKT_VM_ASSETS"] = "/override"

	got = loadLinux(t, env)
	if got.Folders.Assets != "/override" || got.Folders.Store != "/override/run" {
		t.Errorf("environment: %+v", got)
	}
}

func TestUnitState(t *testing.T) {
	t.Chdir(t.TempDir())

	const state = "/proc/self/cwd/state"

	env := environment{"STATE_DIRECTORY": state}

	var warnings strings.Builder

	folders := config.ResolveFolders(env.lookup, "", &warnings)
	if folders.State != state || folders.Logs != state || folders.Store != state {
		t.Fatal(folders)
	}

	if strings.Count(warnings.String(), "XDG_RUNTIME_DIR") != 1 {
		t.Fatal(warnings.String())
	}

	path, err := folders.SocketPath("control", slog.Default())

	info, statErr := os.Stat(folders.Runtime)
	if err != nil || path != state+"/run/control" || statErr != nil || info.Mode().Perm() != 0o700 {
		t.Fatal(path, err, info, statErr)
	}
}

func TestSocketLimit(t *testing.T) {
	t.Parallel()

	server := loadLinux(t, environment{"AFAKT_NO_USER_CONFIG": "1"}).Server
	server.Socket = "/" + strings.Repeat("é", 53)

	err := server.Validate()
	if err != nil {
		t.Fatal(err)
	}

	server.Socket += "x"

	err = server.Validate()
	if err == nil || !strings.Contains(err.Error(), "107 bytes") {
		t.Fatal(err)
	}
}
