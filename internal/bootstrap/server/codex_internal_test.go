// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"errors"
	"log/slog"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/app/llmprofiles"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/network"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const (
	chatGPT      = "chatgpt.com"
	codexAccount = "acct-made-up-7f31"
	codexAccess  = "e30.eyJleHAiOjI1MzQwMjMwMDc5OX0.made-up"
	codexAuth    = `{"OPENAI_API_KEY":null,"auth_mode":"chatgpt","tokens":{` +
		`"id_token":"e30.e30.made-up","access_token":"` + codexAccess + `",` +
		`"refresh_token":"made-up","account_id":"` + codexAccount + `"},` +
		`"last_refresh":"2026-12-25T00:00:00Z"}`
	codexHead = " HTTP/1.1\r\nhost: " + network.ModelName + "\r\nauthorization: Bearer placeholder\r\n"
)

// createCodexProfile makes codex:try in the database that the server opens later.
func createCodexProfile(t *testing.T, folder string, values secrets.ValueStore) {
	t.Helper()

	store, _, err := sqlite.Folder{State: folder, Log: nil}.Open(t.Context())
	requireOK(t, err)

	service := secrets.New(store, values, store, &fakeLock{nil}, slog.Default(),
		deploymentOf(t, store))

	var record secret.Secret

	record.ProjectID, record.Type = defaultProject, secret.CodexLogin
	record.Name, record.Expiry = "codex", secret.ExpiryUnknown
	created, err := service.Create(t.Context(), "tester", record, []byte(codexAuth))
	requireOK(t, err)

	_, err = llmprofiles.New(store, store, service).Create(t.Context(), defaultProject,
		"codex", "try", created.ID)
	requireOK(t, errors.Join(err, store.Close()))
}
