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
	"runtime"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/config"
)

const (
	macOS        = "darwin"
	homeEnv      = "HOME"
	configEnv    = "AFAKT_CONFIG"
	noUserConfig = "no-user-config"
	portKey      = "port"
)

func TestLoadFlags(t *testing.T) {
	t.Parallel()

	const (
		filePort = "port=12"
		envPort  = "AFAKT_PORT"
	)

	for _, test := range []struct {
		name, file string
		env        map[string]string
		changed    map[string]string
		want       uint16
		invalid    bool
	}{
		{"default", "", nil, nil, 8080, false},
		{"file", filePort, nil, nil, 12, false},
		{"env", filePort, map[string]string{envPort: "14"}, nil, 14, false},
		{"flag", filePort, map[string]string{envPort: "14"}, map[string]string{portKey: "0"}, 0, false},
		{"empty", "", map[string]string{envPort: ""}, nil, 0, true},
		{"range", "", nil, map[string]string{portKey: "65536"}, 0, true},
		{"negative", "port=-1", nil, nil, 0, true},
		{"unknown", "secret='x'", nil, map[string]string{portKey: "0"}, 0, true},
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
				if key == configEnv {
					return path, true
				}

				value, ok := test.env[key]

				return value, ok
			}

			got, err := config.LoadFlags(test.changed, lookup, 8080, io.Discard)
			if (err != nil) != test.invalid || got.Port != test.want {
				t.Fatalf("got %v, %v; want port %d, invalid %t", got, err, test.want, test.invalid)
			}
		})
	}
}

func TestConfigReadErrorOmitsPath(t *testing.T) {
	t.Parallel()

	lookup := func(key string) (string, bool) {
		if key == configEnv {
			return "postgres://u:SECRET@db", true
		}

		return "", false
	}

	_, err := config.LoadFlags(nil, lookup, 8080, io.Discard)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected missing config file, got %v", err)
	}

	const want = "could not read config file (AFAKT_CONFIG): "

	message := err.Error()
	if strings.Contains(message, "SECRET") || !strings.Contains(message, want) {
		t.Errorf("unexpected config read error: %s", message)
	}
}

func TestConfigContentErrorsOmitPath(t *testing.T) {
	const marker = "secret-directory"

	root := filepath.Join(t.TempDir(), marker)
	for _, dir := range []string{".git", ".afakt"} {
		err := os.MkdirAll(filepath.Join(root, dir), 0o700)
		if err != nil {
			t.Fatal(err)
		}
	}

	t.Chdir(root)

	path := filepath.Join(root, ".afakt", "config.toml")
	for _, test := range []struct {
		explicit bool
		body     string
		want     string
	}{
		{true, "port=", "config file (AFAKT_CONFIG): expected port = 0..65535: toml:"},
		{false, "[server]", "config file (repository): committed config cannot set listeners or service addresses"},
	} {
		err := os.WriteFile(path, []byte(test.body), 0o600)
		if err != nil {
			t.Fatal(err)
		}

		lookup := func(key string) (string, bool) {
			if key == configEnv && test.explicit {
				return path, true
			}

			return "", false
		}

		_, err = config.LoadFlags(map[string]string{noUserConfig: "true"}, lookup, 8080, io.Discard)
		if err == nil || !strings.Contains(err.Error(), test.want) ||
			strings.Contains(err.Error(), marker) {
			t.Errorf("config %q: got %v, want %q without the path", test.body, err, test.want)
		}
	}
}

func TestLoadFlagsCredentials(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")
	lookup := func(key string) (string, bool) { return path, key == configEnv }

	err := os.WriteFile(path, nil, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	for _, scheme := range []string{"postgres", "nats"} {
		name := scheme + "-url"
		value := scheme + "://user:private@localhost"

		var output strings.Builder

		_, err := config.LoadFlags(map[string]string{name: value}, lookup, 8080, &output)
		if err == nil || !strings.Contains(err.Error(), "--"+name) ||
			strings.Contains(err.Error()+output.String(), "private") {
			t.Errorf("%s: expected a redacted flag error", name)
		}
	}
}

func TestLoadFlagsUserConfig(t *testing.T) {
	const (
		enabled  = "true"
		disabled = "false"
	)

	root := t.TempDir()
	t.Chdir(root)

	dir := "afakt"
	if runtime.GOOS == macOS {
		dir = macUserDir
	}

	err := os.MkdirAll(dir, 0o700)
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(filepath.Join(dir, "config.toml"), []byte("port=42"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	env := map[string]string{
		homeEnv:           root,
		"XDG_CONFIG_HOME": root,
		"XDG_CONFIG_DIRS": filepath.Join(root, "system"),
	}
	lookup := func(key string) (string, bool) {
		value, ok := env[key]

		return value, ok
	}

	for _, test := range []struct {
		envValue string
		changed  map[string]string
		want     uint16
	}{
		{disabled, nil, 42},
		{enabled, nil, 8080},
		{disabled, map[string]string{noUserConfig: enabled}, 8080},
		{enabled, map[string]string{noUserConfig: disabled}, 42},
	} {
		env["AFAKT_NO_USER_CONFIG"] = test.envValue

		got, err := config.LoadFlags(test.changed, lookup, 8080, io.Discard)
		if err != nil || got.Port != test.want {
			t.Errorf(
				"env %s, flags %v: got %d, %v; want %d",
				test.envValue,
				test.changed,
				got.Port,
				err,
				test.want,
			)
		}
	}
}

func TestLoadFlagsAddresses(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")

	err := os.WriteFile(path, nil, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	env := map[string]string{
		configEnv:                  path,
		"AFAKT_TEMPORAL_ADDRESS":   "env",
		"AFAKT_TEMPORAL_NAMESPACE": "namespace",
	}
	lookup := func(key string) (string, bool) {
		value, ok := env[key]

		return value, ok
	}
	changed := map[string]string{
		"temporal-address": "",
		"postgres-url":     "postgres://localhost/db",
		"nats-url":         "nats://localhost",
	}

	got, err := config.LoadFlags(changed, lookup, 8080, io.Discard)
	if err != nil || got.TemporalAddress != "" || got.TemporalNamespace != "namespace" ||
		got.PostgresURL != changed["postgres-url"] || got.NATSURL != changed["nats-url"] {
		t.Errorf("address flags: got %v, %v", got.Addresses, err)
	}
}

const macUserDir = "Library/Application Support/dev.afakt"

func hostFiles(write func(string, string)) []string {
	files := []string{"system/afakt/config.toml", "user/afakt/config.toml"}
	if runtime.GOOS == macOS {
		write(files[0], "invalid")
		write(files[1], "invalid")
		files = []string{macUserDir + "/config.toml"}
	}

	return files
}

func TestFileLayers(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	env := map[string]string{
		"XDG_CONFIG_DIRS": filepath.Join(root, "system"),
		"XDG_CONFIG_HOME": filepath.Join(root, "user"),
		homeEnv:           root,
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

	for index, name := range append(hostFiles(write),
		".afakt/config.toml",
		"common/afakt/config.toml",
		"common/worktrees/one/afakt/config.worktree.toml",
	) {
		want := index + 1
		write(name, fmt.Sprintf("port=%d", want))

		got, err := config.LoadFlags(nil, lookup, 8080, io.Discard)
		if err != nil || int(got.Port) != want {
			t.Fatalf("%s: got %v, %v", name, got, err)
		}
	}

	write(".afakt/config.toml", "[server]\napi_address='100.64.0.1'")

	_, loadErr := config.LoadFlags(nil, lookup, 8080, io.Discard)
	if loadErr == nil {
		t.Fatal("accepted server settings from committed config")
	}

	env[configEnv] = filepath.Join(root, "missing.toml")

	_, err := config.LoadFlags(nil, lookup, 8080, io.Discard)
	if !errors.Is(err, os.ErrNotExist) || strings.Contains(err.Error(), env[configEnv]) {
		t.Fatalf("missing replacement: %v", err)
	}
}

func TestServerBinds(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "config.toml")
	lookup := func(key string) (string, bool) { return path, key == configEnv }
	load := func(body string) config.Server {
		t.Helper()

		err := os.WriteFile(path, []byte(body), 0o600)
		if err != nil {
			t.Fatal(err)
		}

		cfg, err := config.LoadFlags(map[string]string{portKey: "0"}, lookup, 8080, io.Discard)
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

func TestMacFolders(t *testing.T) {
	t.Parallel()

	if runtime.GOOS != macOS {
		t.Skip("macOS folders")
	}

	env := map[string]string{homeEnv: "/Users/test"}
	lookup := func(key string) (string, bool) {
		value, ok := env[key]

		return value, ok
	}

	var cfg config.Config

	paths, err := cfg.Folders(lookup)
	if err != nil || paths.SystemConfig != "/Library/Application Support/dev.afakt/config.toml" {
		t.Fatal(paths, err)
	}

	for _, assets := range []string{"", "/assets"} {
		env["AFAKT_VM_ASSETS"] = assets
		delete(env, homeEnv)

		for _, home := range []string{"", "relative"} {
			if home != "" {
				env[homeEnv] = home
			}

			_, err = cfg.Folders(lookup)
			if !errors.Is(err, os.ErrInvalid) || !strings.Contains(err.Error(), homeEnv) {
				t.Errorf("HOME %q, assets %q: %v", home, assets, err)
			}
		}
	}
}
