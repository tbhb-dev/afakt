// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config_test

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/config"
)

func TestLoad(t *testing.T) {
	t.Parallel()

	const (
		filePort = "port=12"
		envPort  = "AFAKT_PORT"
	)

	for _, test := range []struct {
		name, file string
		env        map[string]string
		args       []string
		want       uint16
		invalid    bool
	}{
		{"default", "", nil, nil, 8080, false},
		{"file", filePort, nil, nil, 12, false},
		{"env", filePort, map[string]string{envPort: "14"}, nil, 14, false},
		{"flag", filePort, map[string]string{envPort: "14"}, []string{"--port=0"}, 0, false},
		{"empty", "", map[string]string{envPort: ""}, nil, 0, true},
		{"range", "", nil, []string{"--port=65536"}, 0, true},
		{"negative", "port=-1", nil, nil, 0, true},
		{"unknown", "secret='x'", nil, []string{"--port=0"}, 0, true},
		{"malformed", "port=", nil, nil, 0, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "config.toml")

			err := os.WriteFile(path, []byte(test.file), 0o600)
			if err != nil {
				t.Fatal(err)
			}

			lookup := func(key string) (string, bool) {
				if key == "AFAKT_CONFIG" {
					return path, true
				}

				value, ok := test.env[key]

				return value, ok
			}

			got, err := config.Load(test.args, lookup, 8080, io.Discard)
			if (err != nil) != test.invalid || got.Port != test.want {
				t.Fatalf("got %v, %v; want port %d, invalid %t", got, err, test.want, test.invalid)
			}
		})
	}
}

func TestFileLayers(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	env := map[string]string{
		"XDG_CONFIG_DIRS": filepath.Join(root, "system"),
		"XDG_CONFIG_HOME": filepath.Join(root, "user"),
	}
	lookup := func(name string) (string, bool) {
		value, found := env[name]

		return value, found
	}
	write := func(name, value string) {
		t.Helper()

		path := filepath.Join(root, name)

		err := os.MkdirAll(filepath.Dir(path), 0o700)
		if err != nil {
			t.Fatal(err)
		}

		err = os.WriteFile(path, []byte(value), 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}
	write(".git", "gitdir: common/worktrees/one")
	write("common/worktrees/one/commondir", "../..")

	for index, name := range []string{
		"system/afakt/config.toml",
		"user/afakt/config.toml",
		".afakt/config.toml",
		"common/afakt/config.toml",
		"common/worktrees/one/afakt/config.worktree.toml",
	} {
		want := index + 1
		write(name, fmt.Sprintf("port=%d", want))

		got, err := config.Load(nil, lookup, 8080, io.Discard)
		if err != nil || int(got.Port) != want {
			t.Fatalf("%s: got %v, %v", name, got, err)
		}
	}

	env["AFAKT_CONFIG"] = filepath.Join(root, "missing.toml")

	_, err := config.Load(nil, lookup, 8080, io.Discard)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing replacement: %v", err)
	}
}
