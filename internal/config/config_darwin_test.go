// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/config"
)

const macUserDir = "Library/Application Support/dev.afakt"

func TestLoadFlagsUserConfig(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)

	testLoadFlagsUserConfig(t, root, macUserDir)
}

func hostFiles(t *testing.T, write func(string, string), _ map[string]string) []string {
	t.Helper()

	write("system/afakt/config.toml", "invalid")
	write("user/afakt/config.toml", "invalid")

	return []string{macUserDir + "/config.toml"}
}

func TestMacStore(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)

	home, moved := filepath.Join(root, "home"), filepath.Join(root, "moved")
	support := filepath.Join(home, macUserDir)
	settings := filepath.Join(root, "config.toml")
	env := map[string]string{homeEnv: home, configEnv: settings}
	lookup := func(name string) (string, bool) {
		value, ok := env[name]

		return value, ok
	}
	load := func(file, override string) (config.Folders, error) {
		t.Helper()

		err := os.WriteFile(settings, []byte(file), 0o600)
		if err != nil {
			t.Fatal(err)
		}

		env["AFAKT_STORAGE_ASSETS"] = override
		cfg, err := config.LoadFlags(nil, lookup, 8080, io.Discard)

		return cfg.Folders, errors.Join(err)
	}

	for _, file := range []string{"", "[storage]\nassets='/from-file'", "[storage]\nassets='relative'"} {
		for override, want := range map[string]string{
			"": support + "/run", moved: moved + "/run", "relative": "relative/run",
		} {
			got, err := load(file, override)
			if err != nil || got.Store != want || got.Runtime != support+"/run" {
				t.Errorf("file %q, override %q: %+v, %v", file, override, got, err)
			}
		}
	}
}

// Local workloads keep their sockets in the temporary directory.
func TestMacLocalFolders(t *testing.T) {
	t.Chdir(t.TempDir())

	home := t.TempDir()
	env := map[string]string{homeEnv: home, configEnv: os.DevNull}
	lookup := func(name string) (string, bool) {
		value, ok := env[name]

		return value, ok
	}

	support := filepath.Join(home, macUserDir)

	got, err := config.LocalFolders(t.Context(), lookup)
	if err != nil || got.State != support+"/state" || got.Runtime == support+"/run" {
		t.Errorf("local workloads: %+v, %v", got, err)
	}
}

// Folders resolve without a home, but loading the host's files doesn't.
func TestMacNoHome(t *testing.T) {
	t.Chdir(t.TempDir())

	env := map[string]string{}
	lookup := func(name string) (string, bool) {
		value, ok := env[name]

		return value, ok
	}

	got, err := config.ResolveFolders(lookup, "")
	if err != nil || got.Store != "" || got.Runtime != "" {
		t.Errorf("no home: %+v, %v", got, err)
	}

	got, err = config.ResolveFolders(lookup, "/from-file")
	if err != nil || got.Store != "" {
		t.Errorf("no home, assets from a file: %+v, %v", got, err)
	}

	_, err = config.LoadFlags(nil, lookup, 8080, io.Discard)
	if err == nil {
		t.Error("loaded the host's files without a home")
	}
}

func TestMacSocket(t *testing.T) {
	t.Chdir(t.TempDir())

	const home = "/home"

	settings := filepath.Join(t.TempDir(), "config.toml")
	folder := "/" + macUserDir + "/run/server.sock"
	// The longest path that fits has 103 bytes.
	fits := "/" + strings.Repeat("h", 102-len(folder))

	for _, test := range []struct{ home, file, want string }{
		{home, "", home + folder},
		{home, "socket=''", home + folder},
		{home, "socket='/tmp/own.sock'", "/tmp/own.sock"},
		{home, "unauthenticated_binds=['loopback']", ""},
		{"", "", ""},
		{fits, "", fits + folder},
		{fits + "h", "", ""},
	} {
		env := map[string]string{homeEnv: test.home, configEnv: settings}
		lookup := func(name string) (string, bool) { return env[name], env[name] != "" }
		written := os.WriteFile(settings, []byte("[server]\n"+test.file), 0o600)

		cfg, err := config.LoadFlags(nil, lookup, 8080, io.Discard)

		err = errors.Join(written, err, cfg.Server.Validate())
		if err != nil || cfg.Server.Socket != test.want {
			t.Errorf("%+v: got %q, %v", test, cfg.Server.Socket, err)
		}

		// Only HOME counts for the path, whatever the settings say.
		folders, _ := config.ResolveFolders(lookup, "")

		path, err := folders.ServerSocket()
		if test.file == "" && (path != test.want || (err == nil) != (path != "")) {
			t.Errorf("home %q: got %q, %v, want %q", test.home, path, err, test.want)
		}
	}

	server := config.Server{
		API: "127.0.0.1", Socket: "/" + strings.Repeat("s", 103),
		UnauthenticatedBinds: []string{"loopback", "unix"},
	}

	err := server.Validate()
	if !errors.Is(err, os.ErrInvalid) {
		t.Errorf("104 bytes: %v", err)
	}
}
