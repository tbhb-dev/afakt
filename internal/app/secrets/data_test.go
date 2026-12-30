// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"testing"

	serversecretsv1 "go.tbhb.dev/afakt/api/server/secrets/v1"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/ownership"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// Each type has a schema file, each file has a type, and a file requires the field that a
// user of the type gets.
func TestSchemaFiles(t *testing.T) {
	t.Parallel()

	files, err := fs.Glob(serversecretsv1.Schemas, "*.json")
	if err != nil {
		t.Fatal(err)
	}

	want := make([]string, 0, len(secret.Types()))

	for _, kind := range secret.Types() {
		want = append(want, string(kind)+".json")

		file, err := serversecretsv1.Schemas.ReadFile(string(kind) + ".json")
		if err != nil {
			t.Fatal(err)
		}

		schema, err := secret.ParseSchema(file)
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}

		err = schema.Check(dataOf(kind, madeUpValue))
		if err != nil {
			t.Errorf("%s: %v", kind, err)
		}

		checkKeywords(t, kind, file)
	}

	if slices.Sort(files); !slices.Equal(files, want) {
		t.Errorf("schema files %v, want %v", files, want)
	}
}

// schemaDocument has every keyword that a schema file of a type may have.
type schemaDocument struct {
	Schema string `json:"$schema"`
	ID     string `json:"$id"`
	Title  string `json:"title"`
	Defs   map[string]struct {
		Description          string                 `json:"description"`
		Type                 string                 `json:"type"`
		AdditionalProperties *bool                  `json:"additionalProperties"`
		Required             []string               `json:"required"`
		Properties           map[string]schemaField `json:"properties"`
	} `json:"$defs"`
}

type schemaField struct {
	Description string `json:"description"`
	Type        string `json:"type"`
	MinLength   int    `json:"minLength"`
	MaxLength   int    `json:"maxLength"`
	Minimum     int64  `json:"minimum"`
	Maximum     int64  `json:"maximum"`
}

// checkKeywords holds a file to what the server applies: one closed object, whose fields
// are required strings or whole numbers with limits, and no other keyword.
func checkKeywords(t *testing.T, kind secret.Type, file []byte) {
	t.Helper()

	var document schemaDocument

	err := json.Unmarshal(file, &document, json.RejectUnknownMembers(true))
	id := "https://schemas.afakt.dev/server/secrets/v1/" + string(kind) + ".json"

	if err != nil || document.ID != id || len(document.Defs) != 1 {
		t.Fatalf("%s: %v, $id %q", kind, err, document.ID)
	}

	for _, one := range document.Defs {
		open := one.AdditionalProperties == nil || *one.AdditionalProperties
		names := slices.Sorted(maps.Keys(one.Properties))

		if one.Type != "object" || open || !slices.Equal(names, one.Required) {
			t.Errorf("%s: %+v", kind, one)
		}

		checkFields(t, kind, one.Properties)
	}
}

func checkFields(t *testing.T, kind secret.Type, fields map[string]schemaField) {
	t.Helper()

	// A renewed file of 32 KiB has to fit, also in ASCII alone. No tool renews a key.
	longest := 32 << 10
	if kind == secret.GitHubApp || kind == secret.SSHKey {
		longest = 16 << 10
	}

	for name, field := range fields {
		var want schemaField

		want.Description, want.Type = field.Description, "string"
		want.MinLength, want.MaxLength = 1, longest

		if kind == secret.GitHubWebhookSecret {
			want.MinLength, want.MaxLength = 32, 1024
		}

		if name == "appID" {
			want.Type, want.MinLength, want.MaxLength = "integer", 0, 0
			want.Minimum, want.Maximum = 1, 1<<53-1
		}

		if field != want {
			t.Errorf("%s: field %s: %+v", kind, name, field)
		}
	}
}

func dataOf(kind secret.Type, value string) secret.Data {
	if kind == secret.GitHubApp {
		return secret.NewData(map[string]any{"appID": 1.0, kind.Field(): value})
	}

	return secret.TextData(kind.Field(), value)
}

// grantAny grants a secret to the part of the server that uses its type.
func grantAny(ctx context.Context, fix fixture, record secret.Secret) (secrets.Grant, error) {
	switch record.Type { //nolint:exhaustive // The gateway takes the rest.
	case secret.GitHubPackagesToken:
		return fix.service.GrantImagePull(ctx, record.ProjectID)
	case secret.GitHubWebhookSecret:
		return fix.service.GrantWebhookCheck(ctx, record.ProjectID)
	}

	return fix.service.GrantForProfile(ctx, record.ID)
}

// An item from before a secret had data counts as missing. The server starts, nothing
// converts or deletes the item, the record says so, and a new secret works.
func TestOldItemsAreMissing(t *testing.T) {
	t.Parallel()

	old := map[secret.Type]string{
		secret.ClaudeCodeOAuthToken: "sk-ant-made-up",
		secret.CodexLogin: `{"auth_mode":"chatgpt","tokens":{"access_token":"made-up"},` +
			`"last_refresh":"2026-12-01T00:00:00Z"}`,
		secret.AgyLogin:            oldSignIn,
		secret.AnthropicAPIKey:     "sk-made-up",
		secret.OpenAIAPIKey:        "12345",
		secret.GeminiAPIKey:        `"made-up"`,
		secret.GitHubPackagesToken: "ghp_madeUp",
		secret.GitHubWebhookSecret: "made-up",
		// The types of keys came after data, so they have no old items.
		secret.GitHubApp: "", secret.SSHKey: "",
	}

	for _, kind := range secret.Types() {
		if old[kind] != "" {
			checkOldItem(t, kind, old[kind])
		}
	}
}

func checkOldItem(t *testing.T, kind secret.Type, old string) {
	t.Helper()

	fix := newFixture()

	var record secret.Secret

	record.ID, record.ProjectID, record.Name = "before-data", "p1", "before-data"
	record.Type, record.State, record.Version = kind, secret.Ready, 1
	fix.database.records[record.ID] = record
	key := secret.Key("d1", record.ID, 1)

	_, err := fix.values.Put(t.Context(), key, []byte(old))
	if err != nil {
		t.Fatal(err)
	}

	_, err = secrets.Start(t.Context(), slog.Default(), named{fix.database, nil}, fix.lock,
		true, fix.values)
	if err != nil {
		t.Fatalf("%s: the server didn't start: %v", kind, err)
	}

	// A pull has its own error for a token that's gone.
	want := secret.ErrSecretNotFound
	if kind == secret.GitHubPackagesToken {
		want = workload.ErrNoImageToken
	}

	_, err = grantAny(t.Context(), fix, record)
	if !errors.Is(err, want) {
		t.Errorf("%s: %v, want %v", kind, err, want)
	}

	kept, err := fix.values.Get(t.Context(), key)
	marked := fix.database.records[record.ID]

	if err != nil || string(kept) != old || marked.State != secret.Missing {
		t.Errorf("%s: item %q, %v, state %s", kind, kept, err, marked.State)
	}

	// The fake database gives every record the same time, so the old one has to go for
	// the new one to count as the newest token.
	delete(fix.database.records, record.ID)
	checkNewSecret(t, fix, kind)
}

func checkNewSecret(t *testing.T, fix fixture, kind secret.Type) {
	t.Helper()

	var fresh secret.Secret

	fresh.ProjectID, fresh.Name, fresh.Type, fresh.State = "p1", "new", kind, secret.Ready

	fresh, err := fix.service.Create(t.Context(), "user", fresh, dataOf(kind, madeUpValue))
	if err != nil {
		t.Fatalf("%s: %v", kind, err)
	}

	grant, err := grantAny(t.Context(), fix, fresh)
	if err != nil || string(grant.Value()) != madeUpValue {
		t.Errorf("%s: %v", kind, err)
	}
}

// If the state can't be written, the error says why, and the item still counts as missing.
func TestOldItemStaysMissing(t *testing.T) {
	t.Parallel()

	fix := newFixture()

	var record secret.Secret

	record.ID, record.Type = "old", secret.ClaudeCodeOAuthToken
	record.State, record.Version = secret.Ready, 1
	fix.database.records[record.ID] = record

	_, err := fix.values.Put(t.Context(), secret.Key("d1", record.ID, 1), []byte(madeUpValue))
	if err != nil {
		t.Fatal(err)
	}

	fix.lock.after = 1 // The lock is gone once the record has been read.

	_, err = fix.service.GrantForProfile(t.Context(), record.ID)

	if !errors.Is(err, secret.ErrSecretNotFound) || !errors.Is(err, ownership.ErrServerLockLost) ||
		fix.database.records[record.ID].State != secret.Ready ||
		strings.Contains(fmt.Sprint(err, fix.output), madeUpValue) {
		t.Errorf("grant: %v, log %q", err, fix.output)
	}
}

// A renewal doesn't start, so it spends no refresh token, if the store can't take the
// longest item that it can make.
func TestRenewalNeedsRoom(t *testing.T) {
	t.Parallel()

	fix, calls := newFixture(), 0
	record := fix.addSignIn(t)
	small := secretstoretest.NewFake(64 << 10)

	_, err := small.Put(t.Context(), secret.Key("d1", record.ID, 1), item(record.Type, oldSignIn))
	if err != nil {
		t.Fatal(err)
	}

	_, creator := fix.renewing(small, new(fakeHomes), func(context.Context) error {
		calls++

		return nil
	})

	err = creator.Refresh(t.Context(), record.ID, 1)
	if !errors.Is(err, secret.ErrSecretTooLarge) || calls != 0 {
		t.Errorf("Refresh() = %v after %d runs of the tool", err, calls)
	}
}

// The 32 KiB count for the encoded data, so a value can be shorter and still too long.
func TestEncodedLimit(t *testing.T) {
	t.Parallel()

	quotes := bytes.Repeat([]byte(`"`), 20<<10)

	assertCreate(t, newCFix(), newReq(quotes, false), secret.ErrSecretTooLarge, 0)
}
