// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server //nolint:testpackage // The linter knows only names that end in _internal_test.go.

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/config"
)

func TestMacSecretSurvivesRestart(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)

	home, moved := filepath.Join(root, "home"), filepath.Join(root, "moved")
	settings := filepath.Join(root, "config.toml")
	load := func(override string) config.Config {
		t.Helper()

		env := map[string]string{
			"HOME": home, "AFAKT_CONFIG": settings, "AFAKT_STORAGE_ASSETS": override,
		}
		cfg, err := config.LoadFlags(nil, func(name string) (string, bool) {
			value, ok := env[name]

			return value, ok
		}, 0, io.Discard)
		requireOK(t, err)

		return cfg
	}

	for name, test := range map[string]struct{ file, override string }{
		"default":            {"", ""},
		"override":           {"", moved + "/a"},
		"absolute file":      {"[storage]\nassets='/nonexistent'", ""},
		"relative file":      {"[storage]\nassets='nonexistent'", ""},
		"file and override":  {"[storage]\nassets='/nonexistent'", moved + "/b"},
		"relative, override": {"[storage]\nassets='nonexistent'", moved + "/c"},
	} {
		t.Log(name)
		requireOK(t, os.RemoveAll(home))
		requireOK(t, os.WriteFile(settings, []byte(test.file), 0o600))
		restart(t, load(test.override).Folders.Store)
	}

	_, err := lockServer(t.Context(), slog.New(slog.DiscardHandler), load("relative"))
	if !errors.Is(err, os.ErrInvalid) {
		t.Errorf("relative override: %v", err)
	}
}

func TestMacDefaultSocket(t *testing.T) {
	home := socketFolder(t)
	t.Chdir(home)

	env := map[string]string{"HOME": home, "AFAKT_NO_USER_CONFIG": "true"}
	lookup := func(name string) (string, bool) { return env[name], env[name] != "" }
	cfg, err := config.LoadFlags(nil, lookup, 0, io.Discard)
	requireOK(t, err)
	checkListeners(t, cfg, 2)

	folder, err := os.Stat(filepath.Join(home, "Library/Application Support/dev.afakt/run"))
	if err != nil || folder.Mode().Perm() != folderMode {
		t.Errorf("folder after the start: %v, %v", folder, err)
	}
}
