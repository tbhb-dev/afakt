// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"encoding/base64"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/agylogin"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/codexlogin"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vendortool"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/support/testkit"
)

// Text that JSON escapes, and text outside ASCII, as it stands in a sign-in file.
const awkward = `\"\\\né<&> é ß ∑ 🙂 ` + " "

// fullFile is head and tail with as many escaped characters between them as make 32 KiB,
// and a line break at the end.
func fullFile(head, tail string) string {
	const limit, pair = 32 << 10, `\"`

	start, end := head+`"pad":"`+awkward, `",`+tail+"\n"
	left := limit - len(start) - len(end)

	return start + strings.Repeat(pair, left/len(pair)) + strings.Repeat("x", left%len(pair)) + end
}

func codexFile(exp time.Time, refresh string) (string, string) {
	claims := base64.RawURLEncoding.EncodeToString(fmt.Appendf(nil, `{"exp":%d}`, exp.Unix()))
	head := `{"auth_mode":"chatgpt",`
	tail := `"tokens":{"access_token":"e30.` + claims + `.made-up","account_id":"a",` +
		`"refresh_token":"` + refresh + `","id_token":"made-up-i"}}`

	return head, tail
}

func agyFile(exp time.Time, access string) (string, string) {
	return `{`, fmt.Sprintf(`"token":{"access_token":%q,"refresh_token":"made-up-r",`+
		`"expiry":%q},"unified":true}`, access, exp.UTC().Format(time.RFC3339))
}

// signInCase is one vendor's sign-in from the person to the renewed item.
type signInCase struct {
	kind                  secret.Type
	given, kept, renewed  string
	version, input, after string // What the stand-in prints, reads, and writes.
}

func signInCases() []signInCase {
	old, later := time.Now().Add(time.Minute), time.Now().Add(time.Hour)
	head, tail := codexFile(old, "made-up-r")
	codex := " " + head + `"note":"` + awkward + `",` + tail + "\r\n"
	agyHead, agyTail := agyFile(old, "made-up-old")
	agy := agyHead + `"note":"` + awkward + `",` + agyTail

	return []signInCase{
		{
			secret.CodexLogin, codex, codex, fullFile(codexFile(later, "made-up-2")),
			"codex-cli 0.180.0", ".codex/auth.json", ".codex/auth.json",
		},
		{
			secret.AgyLogin, " \n" + agy + "\n\n ", agy, fullFile(agyFile(later, "made-up-new")),
			"1.6.4", ".gemini/antigravity-cli/antigravity-oauth-token",
			".gemini/antigravity-cli/antigravity-oauth-token-unified",
		},
	}
}

// The vendor's tool gets exactly the bytes that the person gave, except for the space at
// both ends for agy. After a renewal, the store has exactly the bytes that the tool wrote,
// also for a file of 32 KiB, which is longer than that once it's encoded.
func TestSignInFilesStayByteForByte(t *testing.T) {
	t.Parallel()

	for _, test := range signInCases() {
		t.Run(string(test.kind), func(t *testing.T) {
			t.Parallel()

			checkSignIn(t, test)
		})
	}
}

// addStandIn adds the provider of the case, whose tool keeps what it gets in the file seen,
// and then writes the file renewed in its place.
func addStandIn(
	t *testing.T, providers map[secret.Type]secrets.Provider, test signInCase,
	seen, renewed string,
) {
	t.Helper()

	dir := t.TempDir()
	script := fmt.Sprintf("#!/bin/sh\n[ \"$1\" = --version ] && { echo '%s'; exit 0; }\n"+
		"cp \"$HOME/%s\" '%s' && cp '%s' \"$HOME/%s\"\n",
		test.version, test.input, seen, renewed, test.after)

	if test.kind == secret.CodexLogin {
		testkit.WriteProgram(t, filepath.Join(dir, "codex"), []byte(script))

		vendor := codexlogin.Codex("")
		vendor.Folders = []string{dir}
		providers[test.kind] = codexlogin.New(vendor)

		return
	}

	testkit.WriteProgram(t, filepath.Join(dir, "agy"), []byte(script))

	vendor := agylogin.Agy("")
	vendor.Folders = []string{dir}
	providers[test.kind] = agylogin.New(vendor)
}

func checkSignIn(t *testing.T, test signInCase) {
	t.Helper()

	ctx, out, state := t.Context(), t.TempDir(), stateFolder(t)
	seen, renewed := filepath.Join(out, "seen"), filepath.Join(out, "renewed")
	requireOK(t, os.WriteFile(renewed, []byte(test.renewed), 0o600))

	store, _, err := sqlite.Folder{State: state, Log: nil}.Open(ctx)
	requireOK(t, err)

	defer func() { requireOK(t, store.Close()) }()

	values, log := secretstoretest.NewFake(0), slog.New(slog.DiscardHandler)
	service := secrets.New(store, values, store, &fakeLock{nil}, log, deploymentOf(t, store))
	homes, err := vendortool.PrepareSignIns(ctx, log, state)
	requireOK(t, err)

	providers := make(map[secret.Type]secrets.Provider)
	addStandIn(t, providers, test, seen, renewed)

	creator := secrets.NewCreator(service, providers, homes, nil)

	var request secrets.NewSecret

	request.Record.ProjectID, request.Record.Name = defaultProject, "sign-in"
	request.Record.Type, request.Actor = test.kind, "person"
	request.Data = secret.TextData(test.kind.Field(), test.given)
	request.SkipCheck = test.kind == secret.AgyLogin // Nothing can check agy's.

	record, err := creator.Create(ctx, request)
	requireOK(t, err)

	first, err := service.GrantForProfile(ctx, record.ID)
	requireOK(t, err)
	requireOK(t, creator.Refresh(ctx, record.ID, 1))

	second, err := service.GrantForProfile(ctx, record.ID)
	requireOK(t, err)

	got, err := fs.ReadFile(os.DirFS(out), "seen")
	requireOK(t, err)

	if string(first.Value()) != test.kept || string(got) != test.kept {
		t.Errorf("the person's file changed: grant %q, tool %q", first.Value(), got)
	}

	item, err := values.Get(ctx, secret.Key(deploymentOf(t, store), record.ID, 2))
	requireOK(t, err)

	if len(test.renewed) != 32<<10 || len(item) <= 32<<10 {
		t.Fatalf("the case is too small: file %d, item %d", len(test.renewed), len(item))
	}

	if string(second.Value()) != test.renewed || second.Version != 2 {
		t.Errorf("the renewed file changed: %d bytes, version %d",
			len(second.Value()), second.Version)
	}
}
