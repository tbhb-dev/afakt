// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vendortool_test

import (
	"bytes"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vendortool"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const (
	private = 0o700
	signIns = "sign-ins"
)

// stateFolder returns a folder that doesn't exist yet, by a path without links.
func stateFolder(t *testing.T) string {
	t.Helper()

	folder, err := filepath.EvalSymlinks(t.TempDir()) // On a Mac, /tmp is a link.
	requireOK(t, err)

	return filepath.Join(folder, "state")
}

func requireOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// signInCase is a server's folder, what's wrong with it, and what PrepareSignIns says.
type signInCase struct {
	prepare  func(store string) error
	noFolder bool
	postgres bool
	wantErr  error
}

func signInCases(root string) map[string]signInCase {
	moved := filepath.Join(root, "moved")
	open := func(folder string) error {
		return os.Chmod(folder, 0o775) // #nosec G302 -- The test needs a folder that a group writes to.
	}

	fine := func(string) error { return nil }

	return map[string]signInCase{
		"good": {fine, false, false, nil},
		"open parent": {func(store string) error {
			return open(filepath.Dir(store))
		}, false, false, nil},
		"open parent of a link": {func(store string) error {
			return errors.Join(
				os.MkdirAll(moved, private), os.Rename(store, moved+"/run"),
				os.Symlink("../moved/run", store), open(moved),
			)
		}, false, false, nil},
		"postgres":           {fine, false, true, secrets.ErrPostgres},
		"postgres no folder": {fine, true, true, secrets.ErrPostgres},
		"memory":             {fine, true, false, secrets.ErrMemoryDatabase},
	}
}

func TestPrepareSignIns(t *testing.T) {
	t.Parallel()

	root := stateFolder(t)

	for name, test := range signInCases(root) {
		store := filepath.Join(root, name, "run")
		left := filepath.Join(store, signIns, "home-left")

		requireOK(t, os.MkdirAll(left, private))
		requireOK(t, errors.Join(os.WriteFile(store+"/link.sock", nil, 0o600), test.prepare(store)))

		if test.noFolder {
			store = ""
		}

		checkSignIns(t, name, store, left, root, test)
	}
}

func checkSignIns(t *testing.T, name, store, left, root string, test signInCase) {
	t.Helper()

	var logs bytes.Buffer

	log := slog.New(slog.NewTextHandler(&logs, nil))
	homes, err := vendortool.PrepareSignIns(t.Context(), log, store, test.postgres)

	if !errors.Is(err, test.wantErr) || (err == nil) != (homes.Root != "") {
		t.Errorf("%s: got %v, %v, want %v", name, homes, err, test.wantErr)
	}

	if err != nil && strings.Contains(err.Error(), root) {
		t.Errorf("%s: the error names a path: %v", name, err)
	}

	// Without a database on disk, there's no folder to sweep.
	swept := store != ""
	checkLeft(t, name, left, swept, logs.String())
}

func checkLeft(t *testing.T, name, left string, swept bool, logs string) {
	t.Helper()

	_, statErr := os.Stat(left)
	_, linkErr := os.Stat(filepath.Join(filepath.Dir(left), "..", "link.sock"))

	if errors.Is(statErr, fs.ErrNotExist) != swept || (swept && linkErr != nil) || logs != "" {
		t.Errorf("%s: left %v, link %v, log %s", name, statErr, linkErr, logs)
	}
}

// The sweep deletes what's in sign-ins, so it never follows a link to someone's folder.
func TestSignInsLinkStays(t *testing.T) {
	t.Parallel()

	for postgres, want := range map[bool]error{
		false: secret.ErrSecretStoreUnavailable, true: secrets.ErrPostgres,
	} {
		root := stateFolder(t)
		store, target := filepath.Join(root, "run"), filepath.Join(root, "target")
		folder, file := filepath.Join(target, "home-other"), filepath.Join(target, "file")

		requireOK(t, errors.Join(
			os.MkdirAll(store, private), os.MkdirAll(folder, private),
			os.WriteFile(file, nil, 0o600),
			os.Chmod(target, 0o750), // #nosec G302 -- It has to keep this mode.
			os.Symlink(target, filepath.Join(store, signIns)),
		))

		var logs bytes.Buffer

		log := slog.New(slog.NewTextHandler(&logs, nil))

		homes, err := vendortool.PrepareSignIns(t.Context(), log, store, postgres)
		if !errors.Is(err, want) || homes.Root != "" {
			t.Errorf("postgres %t: got %v, %v, want %v", postgres, homes, err, want)
		}

		_, folderErr := os.Stat(folder)
		_, fileErr := os.Stat(file)

		info, err := os.Stat(target)
		if err != nil || info.Mode().Perm() != 0o750 || errors.Join(folderErr, fileErr) != nil ||
			!strings.Contains(logs.String(), "isn't a folder") ||
			!strings.Contains(logs.String(), "hold a token") {
			t.Errorf("postgres %t: %v, log %s", postgres,
				errors.Join(err, folderErr, fileErr), &logs)
		}
	}
}

// The homes are in the path that was checked. A link that someone moves afterwards leads
// no home to another place.
func TestSignInsUseCheckedPath(t *testing.T) {
	t.Parallel()

	root := stateFolder(t)
	inside, elsewhere := filepath.Join(root, "inside"), filepath.Join(root, "elsewhere")
	link := filepath.Join(root, "link")

	requireOK(t, errors.Join(
		os.MkdirAll(inside, private), os.MkdirAll(elsewhere, private), os.Symlink(inside, link),
	))

	homes, err := vendortool.PrepareSignIns(t.Context(), slog.New(slog.DiscardHandler), link, false)
	requireOK(t, err)

	if want := filepath.Join(inside, signIns); homes.Root != want {
		t.Fatalf("root = %q, want %q", homes.Root, want)
	}

	requireOK(t, errors.Join(os.Remove(link), os.Symlink(elsewhere, link)))

	home, err := homes.Make()
	requireOK(t, err)

	if filepath.Dir(home) != homes.Root {
		t.Errorf("home %q isn't in %q", home, homes.Root)
	}

	left, _ := os.ReadDir(elsewhere)
	if len(left) != 0 {
		t.Errorf("the moved link got %v", left)
	}
}
