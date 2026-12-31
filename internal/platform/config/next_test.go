// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config_test

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/config"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
)

const (
	nextConfigEnv = "AFAKT_NEXT_CONFIG"
	privateValue  = "private-value"
)

type nextConfig struct {
	Web struct {
		Origin  string            `toml:"origin"`
		Enabled bool              `toml:"enabled"`
		Hosts   []string          `toml:"hosts"`
		Headers map[string]string `toml:"headers"`
	} `toml:"web"`
}

type nextResolver struct{ resolver }

func (r nextResolver) HostConfigFiles(_ folders.Lookup, family string) ([]string, error) {
	if family != "afakt-next" {
		return nil, os.ErrInvalid
	}

	return r.files, r.err
}

func nextFile(t *testing.T, data string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "config.toml")

	err := os.WriteFile(path, []byte(data), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	return path
}

func TestLoadNextIgnoresCheckout(t *testing.T) {
	t.Chdir(t.TempDir())

	for _, subdir := range []string{".git", repositoryConfigDir} {
		err := os.Mkdir(subdir, 0o700)
		if err != nil {
			t.Fatal(err)
		}
	}

	err := os.WriteFile(
		filepath.Join(repositoryConfigDir, "config.toml"),
		[]byte("invalid!"),
		0o600,
	)
	if err != nil {
		t.Fatal(err)
	}

	var (
		got    nextConfig
		driver nextResolver
	)

	err = (config.Loader{Folders: driver}).LoadNext(&got, noEnv)
	if err != nil {
		t.Fatal(err)
	}
}

func TestLoadNextLayers(t *testing.T) {
	t.Parallel()

	system := nextFile(t, `
[web]
origin = 'https://system.example'
hosts = ['system']
[web.headers]
'X.System' = 'system'
overlap = 'system'
[worker]
any_key = 'ignored'
[worker.nested]
another_key = true
`)
	user := nextFile(t, `web = { hosts = [], headers = { overlap = 'user' } }
worker = { other_key = 'ignored' }
`)
	paths := []string{filepath.Join(t.TempDir(), "missing-system.toml"), system, user}
	loader := config.Loader{Folders: nextResolver{resolver{paths, nil, false}}}

	var got nextConfig

	got.Web.Enabled = true
	got.Web.Headers = map[string]string{"retained": "from defaults"}

	lookup := func(name string) (string, bool) {
		if name != nextConfigEnv {
			t.Fatalf("looked up %s", name)
		}

		return "", true
	}

	err := loader.LoadNext(&got, lookup, "worker")
	if err != nil {
		t.Fatal(err)
	}

	wantHeaders := map[string]string{
		"retained": "from defaults",
		"X.System": "system",
		"overlap":  "user",
	}
	if got.Web.Origin != "https://system.example" || !got.Web.Enabled ||
		len(got.Web.Hosts) != 0 || !maps.Equal(got.Web.Headers, wantHeaders) {
		t.Errorf("web configuration: %+v", got.Web)
	}
}

func TestLoadNextOverride(t *testing.T) {
	t.Parallel()

	path := nextFile(t, "[web]\norigin = 'https://override.example'\n")
	loader := config.Loader{Folders: nextResolver{resolver{nil, errNoFolders, false}}}

	var got nextConfig

	got.Web.Enabled = true

	err := loader.LoadNext(&got, only(nextConfigEnv, path))
	if err != nil {
		t.Fatal(err)
	}

	if got.Web.Origin != "https://override.example" || !got.Web.Enabled {
		t.Errorf("web configuration: %+v", got.Web)
	}

	missing := filepath.Join(t.TempDir(), privateValue)

	err = loader.LoadNext(&got, only(nextConfigEnv, missing))
	if err == nil || !errors.Is(err, os.ErrNotExist) ||
		!strings.Contains(err.Error(), nextConfigEnv) ||
		strings.Contains(err.Error(), privateValue) {
		t.Errorf("missing override: %v", err)
	}
}

func TestLoadNextInvalidFile(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ name, data, want string }{
		{"unknown table", "[other]\norigin = 'private-value'", "other"},
		{"unknown key", "web = { worker = 'private-value' }", "worker"},
		{"ignored name is a scalar", "worker = 'private-value'", "worker"},
		{"wrong type", "[web]\nenabled = 'private-value'", "invalid configuration value"},
		{"malformed TOML", "[web]\norigin = private-value", "invalid TOML"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			path := nextFile(t, test.data)
			loader := config.Loader{Folders: nextResolver{resolver{[]string{path}, nil, false}}}

			var got nextConfig

			err := loader.LoadNext(&got, noEnv, "worker")
			if err == nil || !strings.Contains(err.Error(), path) ||
				!strings.Contains(
					err.Error(),
					test.want,
				) || strings.Contains(err.Error(), privateValue) {
				t.Errorf("file error: %v", err)
			}
		})
	}
}
