// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const (
	createRoute = "POST /api/v1/secrets"
	private     = 0o700
)

func signIn() string {
	return `{"name":"claude","type":"claude-code-oauth-token","value":"` +
		base64.StdEncoding.EncodeToString([]byte(routeValue)) + `"}`
}

// fakeClaude keeps the value that it gets, and hands the home of a check to the test.
type fakeClaude func(home string)

func (fakeClaude) Create(
	ctx context.Context, _ string, person port.SecretPerson, _ port.SecretOptions,
) (port.SecretResult, error) {
	var result port.SecretResult

	value, err := person.Ask(ctx, port.SecretQuestion{}) //nolint:exhaustruct_v5 // A fake.
	result.Value = value

	return result, err //nolint:wrapcheck // A fake.
}

func (f fakeClaude) Check(
	_ context.Context, home string, _ port.SecretValue,
) (port.SecretAccount, error) {
	f(home)

	return port.SecretAccount{ClientID: "", Name: ""}, nil
}

// stateFolder returns a folder for a server, by a path without links.
func stateFolder(t *testing.T) string {
	t.Helper()

	folder, err := filepath.EvalSymlinks(socketFolder(t)) // On a Mac, /tmp is a link.
	requireOK(t, err)

	return filepath.Join(folder, "state")
}

// startSignIns runs a whole server whose database is in state, or in memory. It returns
// what sends a request, and what stops the server.
func startSignIns(
	t *testing.T, logs *bytes.Buffer, state string, values port.SecretValueStore, claude fakeClaude,
	dial llmupstream.Dial, roots *x509.CertPool,
) (func(target, body string) (int, string), func()) {
	t.Helper()

	cfg := listenerConfig("127.0.0.1", filepath.Join(socketFolder(t), "s"))
	cfg.Folders.Store = state

	if dial != nil {
		cfg.Folders.Link = filepath.Join(state, "link.sock")
	}

	addresses, done := make(chan string, 2), make(chan error, 1)
	log := slog.New(listenerLog{slog.NewTextHandler(logs, nil), addresses})
	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	//nolint:exhaustive // As in secretProviders.
	claudeOnly := map[secret.Type]port.SecretProvider{secret.ClaudeCodeOAuthToken: claude}

	go func() { done <- run(ctx, log, cfg, values, claudeOnly, dial, roots) }()

	for range 2 {
		select {
		case <-addresses:
		case err := <-done:
			t.Fatal(err)
		}
	}

	return caller(t, unixNetwork, cfg.Server.Socket), func() {
		cancel()
		requireOK(t, <-done)
	}
}

// checkKept expects one value, and no home for a tool.
func checkKept(t *testing.T, state string, values port.SecretValueStore) {
	t.Helper()

	keys, listErr := values.List(t.Context(), "")
	homes, readErr := os.ReadDir(filepath.Join(state, signInFolder))

	err := errors.Join(listErr, readErr)
	if err != nil || len(keys) != 1 || len(homes) != 0 {
		t.Errorf("values %v, homes %v: %v", keys, homes, err)
	}
}

func TestSignInSurvivesRestart(t *testing.T) {
	t.Parallel()

	var (
		logs bytes.Buffer
		home string
		mode fs.FileMode
	)

	values, state := secretstoretest.NewFake(0), stateFolder(t)
	send, stop := startSignIns(t, &logs, state, values, func(folder string) {
		info, err := os.Stat(folder)
		if err == nil {
			home, mode = folder, info.Mode()
		}
	}, nil, nil)

	status, answer := send(createRoute, signIn())
	if status != http.StatusCreated || mode != fs.ModeDir|private ||
		filepath.Dir(home) != filepath.Join(state, signInFolder) {
		t.Errorf("create: %d %s, home %q with mode %v", status, answer, home, mode)
	}

	checkKept(t, state, values)
	stop()

	// A killed server leaves the home of a check behind.
	requireOK(t, os.MkdirAll(filepath.Join(state, signInFolder, "home-killed", "work"), private))

	send, stop = startSignIns(t, &logs, state, values, nil, nil, nil)
	checkKept(t, state, values)

	_, list := send("GET /api/v1/secrets", "")
	for _, want := range []string{`"name":"claude"`, `"state":"ready"`, `"created_at":"2`} {
		if strings.Count(list, want) != 1 {
			t.Errorf("after the restart: %s, want %s once", list, want)
		}
	}

	stop()

	for _, value := range []string{routeValue, base64.StdEncoding.EncodeToString([]byte(routeValue))} {
		if strings.Contains(logs.String()+answer+list, value) {
			t.Errorf("the value left the server: %s %s %s", &logs, answer, list)
		}
	}
}

func TestSignInNeedsDisk(t *testing.T) {
	temporary := socketFolder(t)
	t.Setenv("TMPDIR", temporary)

	var logs bytes.Buffer

	send, stop := startSignIns(t, &logs, "", secretstoretest.NewFake(0), nil, nil, nil)

	status, answer := send(createRoute, signIn())
	if status != http.StatusServiceUnavailable ||
		!strings.Contains(answer, "secret-store-unavailable") {
		t.Errorf("create: %d %s", status, answer)
	}

	stop()

	left, err := os.ReadDir(temporary)
	if err != nil || len(left) != 0 {
		t.Errorf("temporary folder: %v, %v", left, err)
	}
}

func TestSignInHomes(t *testing.T) {
	t.Parallel()

	root := stateFolder(t)
	moved := filepath.Join(root, "moved")
	requireOK(t, os.MkdirAll(moved, private))

	open := func(folder string) error {
		return os.Chmod(folder, 0o777) // #nosec G302 -- Another user can write.
	}

	const good = "good"

	for name, prepare := range map[string]func(store string) error{
		good: func(string) error { return nil },
		"link": func(store string) error {
			homes, target := filepath.Join(store, signInFolder), filepath.Join(root, "target")

			return errors.Join(os.Rename(homes, target), os.Symlink(target, homes))
		},
		"open parent": func(store string) error { return open(filepath.Dir(store)) },
		"open parent of a link": func(store string) error {
			return errors.Join(os.Rename(store, moved+"/run"), os.Symlink("../moved/run", store), open(moved))
		},
		"postgres": func(string) error { return nil },
	} {
		store := filepath.Join(root, name, "run")
		left := filepath.Join(store, signInFolder, "home-left")
		requireOK(t, os.MkdirAll(left, private))
		requireOK(t, errors.Join(os.WriteFile(store+"/link.sock", nil, 0o600), prepare(store)))

		cfg, want := listenerConfig("", ""), "<nil>"
		cfg.Folders.Store = store

		switch name {
		case good:
			want = "{" + filepath.Dir(left) + "}"
		case "postgres":
			cfg.PostgresURL = "postgres://db"
		}

		got := fmt.Sprint(signInHomes(t.Context(), slog.New(slog.DiscardHandler), cfg))

		_, err := os.Stat(left)
		_, linkErr := os.Stat(store + "/link.sock")

		if got != want || errors.Is(err, fs.ErrNotExist) != (name == good) || linkErr != nil {
			t.Errorf("%s: got %s, want %s, and what's left: %v, %v", name, got, want, err, linkErr)
		}
	}

	if replaceable(os.Geteuid(), private) || !replaceable(os.Geteuid()+1, private) {
		t.Error("another user's folder has to be unsafe, and only that one")
	}
}
