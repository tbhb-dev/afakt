// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config_test

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/config"
)

const freePortFlag = "--port=0"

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
		{"flag", filePort, map[string]string{envPort: "14"}, []string{freePortFlag}, 0, false},
		{"empty", "", map[string]string{envPort: ""}, nil, 0, true},
		{"range", "", nil, []string{"--port=65536"}, 0, true},
		{"negative", "port=-1", nil, nil, 0, true},
		{"unknown", "secret='x'", nil, []string{freePortFlag}, 0, true},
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

	write(".afakt/config.toml", "[server]\napi_address='100.64.0.1'")

	_, loadErr := config.Load(nil, lookup, 8080, io.Discard)
	if loadErr == nil {
		t.Fatal("accepted server settings from committed config")
	}

	env["AFAKT_CONFIG"] = filepath.Join(root, "missing.toml")

	_, err := config.Load(nil, lookup, 8080, io.Discard)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing replacement: %v", err)
	}
}

func TestServerBinds(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "config.toml")
	lookup := func(key string) (string, bool) { return path, key == "AFAKT_CONFIG" }
	load := func(body string) config.Server {
		t.Helper()

		err := os.WriteFile(path, []byte(body), 0o600)
		if err != nil {
			t.Fatal(err)
		}

		cfg, err := config.Load([]string{freePortFlag}, lookup, 8080, io.Discard)
		if err != nil {
			t.Fatal(err)
		}

		return cfg.Server
	}
	defaults := load("[server]\nsocket='/tmp/api.sock'")

	checkListeners(t, defaults)

	custom := load(`[server]
api_address="fd00::1"
gateway_address="127.0.0.1:0"
preview_address="[::1]:0"
unauthenticated_binds=["loopback","fd00::1","8.8.8.8","::"]
`)

	err := custom.Validate()
	if err != nil {
		t.Fatal(err)
	}

	custom.Socket = "/tmp/api.sock"
	if !errors.Is(custom.Validate(), config.ErrBind) {
		t.Error("accepted unlisted socket")
	}

	custom.Socket = ""
	for _, host := range []string{"8.8.8.8", "::", "100.64.1.2"} {
		custom.API = host
		if !errors.Is(custom.Validate(), config.ErrBind) {
			t.Errorf("accepted %s", host)
		}
	}
}

func checkListeners(t *testing.T, defaults config.Server) {
	t.Helper()

	for _, test := range []struct {
		host    string
		allowed bool
	}{
		{"127.0.0.1", true},
		{"::1", true},
		{"100.64.0.0", true},
		{"100.127.255.255", true},
		{"0.0.0.0", false},
		{"::", false},
		{"::ffff:0.0.0.0", false},
		{"100.63.255.255", false},
		{"100.128.0.0", false},
		{"8.8.8.8", false},
		{"2606:4700:4700::1111", false},
		{"192.168.0.1", false},
		{"fd00::1", false},
		{"localhost", false},
	} {
		for _, listener := range []string{"api", "gateway", "preview"} {
			settings := defaults

			switch listener {
			case "api":
				settings.API = test.host
			case "gateway":
				settings.Gateway = net.JoinHostPort(test.host, "0")
			case "preview":
				settings.Preview = net.JoinHostPort(test.host, "0")
			}

			err := settings.Validate()
			if test.allowed && err != nil || !test.allowed && !errors.Is(err, config.ErrBind) {
				t.Errorf("%s %s: %v", listener, test.host, err)
			}
		}
	}
}
