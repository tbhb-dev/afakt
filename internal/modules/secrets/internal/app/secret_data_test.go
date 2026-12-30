// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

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
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/app"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/secrets/secretstest"
	"go.tbhb.dev/afakt/internal/platform/ownership"
)

// Each type has a schema file, each file has a type, and a file requires the field that a
// user of the type gets.
func TestSchemaFiles(t *testing.T) {
	t.Parallel()

	files, err := fs.Glob(serversecretsv1.Schemas, "*.json")
	if err != nil {
		t.Fatal(err)
	}

	want := make([]string, 0, len(secrets.Types()))

	for _, kind := range secrets.Types() {
		want = append(want, string(kind)+".json")

		file, err := serversecretsv1.Schemas.ReadFile(string(kind) + ".json")
		if err != nil {
			t.Fatal(err)
		}

		schema, err := secrets.ParseSchema(file)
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
func checkKeywords(t *testing.T, kind secrets.Type, file []byte) {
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

func checkFields(t *testing.T, kind secrets.Type, fields map[string]schemaField) {
	t.Helper()

	// A renewed file of 32 KiB has to fit, also in ASCII alone. No tool renews a key.
	longest := 32 << 10
	if kind == secrets.GitHubApp || kind == secrets.SSHKey {
		longest = 16 << 10
	}

	for name, field := range fields {
		var want schemaField

		want.Description, want.Type = field.Description, "string"
		want.MinLength, want.MaxLength = 1, longest

		if name == "appID" {
			want.Type, want.MinLength, want.MaxLength = "integer", 0, 0
			want.Minimum, want.Maximum = 1, 1<<53-1
		}

		if field != want {
			t.Errorf("%s: field %s: %+v", kind, name, field)
		}
	}
}

func dataOf(kind secrets.Type, value string) secrets.Data {
	if kind == secrets.GitHubApp {
		return secrets.NewData(map[string]any{"appID": 1.0, kind.Field(): value})
	}

	return secrets.TextData(kind.Field(), value)
}

// notForModels are the types that no grant of the LLM gateway hands out.
func notForModels() []secrets.Type {
	return []secrets.Type{
		secrets.GitHubApp, secrets.GitHubPackagesToken, secrets.GitHubToken, secrets.SSHKey,
	}
}

// grantAny grants a secret to the part of the server that uses its type.
func grantAny(ctx context.Context, fix fixture, record secrets.Secret) (secrets.Grant, error) {
	if record.Type == secrets.GitHubPackagesToken {
		return fix.service.GrantImagePull(ctx, record.ProjectID)
	}

	return fix.service.GrantForProfile(ctx, record.ID)
}

// An item from before a secret had data counts as missing. The server starts, nothing
// converts or deletes the item, the record says so, and a new secret works.
func TestOldItemsAreMissing(t *testing.T) {
	t.Parallel()

	old := map[secrets.Type]string{
		secrets.ClaudeCodeOAuthToken: "sk-ant-made-up",
		secrets.CodexLogin: `{"auth_mode":"chatgpt","tokens":{"access_token":"made-up"},` +
			`"last_refresh":"2026-12-01T00:00:00Z"}`,
		secrets.AgyLogin:            oldSignIn,
		secrets.AnthropicAPIKey:     "sk-made-up",
		secrets.OpenAIAPIKey:        "12345",
		secrets.GeminiAPIKey:        `"made-up"`,
		secrets.GitHubPackagesToken: "ghp_madeUp",
		// The types of keys and of a GitHub token came after data, so they have no old items.
		secrets.GitHubApp: "", secrets.GitHubToken: "", secrets.SSHKey: "",
	}

	for _, kind := range secrets.Types() {
		if old[kind] != "" {
			checkOldItem(t, kind, old[kind])
		}
	}
}

func checkOldItem(t *testing.T, kind secrets.Type, old string) {
	t.Helper()

	fix := newFixture()

	var record secrets.Secret

	record.ID, record.ProjectID, record.Name = "before-data", "p1", "before-data"
	record.Type, record.State, record.Version = kind, secrets.Ready, 1
	fix.database.records[record.ID] = record
	key := domain.Key("d1", record.ID, 1)

	_, err := fix.values.Put(t.Context(), key, []byte(old))
	if err != nil {
		t.Fatal(err)
	}

	_, err = app.Start(t.Context(), slog.Default(), named{fix.database, nil}, fix.lock,
		true, fix.values)
	if err != nil {
		t.Fatalf("%s: the server didn't start: %v", kind, err)
	}

	// A pull has its own error for a token that's gone.
	want := secrets.ErrSecretNotFound
	if kind == secrets.GitHubPackagesToken {
		want = secrets.ErrNoImageToken
	}

	_, err = grantAny(t.Context(), fix, record)
	if !errors.Is(err, want) {
		t.Errorf("%s: %v, want %v", kind, err, want)
	}

	kept, err := fix.values.Get(t.Context(), key)
	marked := fix.database.records[record.ID]

	if err != nil || string(kept) != old || marked.State != secrets.Missing {
		t.Errorf("%s: item %q, %v, state %s", kind, kept, err, marked.State)
	}

	// The fake database gives every record the same time, so the old one has to go for
	// the new one to count as the newest token.
	delete(fix.database.records, record.ID)
	checkNewSecret(t, fix, kind)
}

func checkNewSecret(t *testing.T, fix fixture, kind secrets.Type) {
	t.Helper()

	var fresh secrets.Secret

	fresh.ProjectID, fresh.Name, fresh.Type, fresh.State = "p1", "new", kind, secrets.Ready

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

	var record secrets.Secret

	record.ID, record.Type = "old", secrets.ClaudeCodeOAuthToken
	record.State, record.Version = secrets.Ready, 1
	fix.database.records[record.ID] = record

	_, err := fix.values.Put(t.Context(), domain.Key("d1", record.ID, 1), []byte(madeUpValue))
	if err != nil {
		t.Fatal(err)
	}

	fix.lock.after = 1 // The lock is gone once the record has been read.

	_, err = fix.service.GrantForProfile(t.Context(), record.ID)

	if !errors.Is(err, secrets.ErrSecretNotFound) || !errors.Is(err, ownership.ErrServerLockLost) ||
		fix.database.records[record.ID].State != secrets.Ready ||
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
	small := secretstest.NewFake(64 << 10)

	_, err := small.Put(t.Context(), domain.Key("d1", record.ID, 1), item(record.Type, oldSignIn))
	if err != nil {
		t.Fatal(err)
	}

	_, creator := fix.renewing(small, new(fakeHomes), func(context.Context) error {
		calls++

		return nil
	})

	err = creator.Refresh(t.Context(), record.ID, 1)
	if !errors.Is(err, secrets.ErrSecretTooLarge) || calls != 0 {
		t.Errorf("Refresh() = %v after %d runs of the tool", err, calls)
	}
}

// The 32 KiB count for the encoded data, so a value can be shorter and still too long.
func TestEncodedLimit(t *testing.T) {
	t.Parallel()

	quotes := bytes.Repeat([]byte(`"`), 20<<10)

	assertCreate(t, newCFix(), newReq(quotes, false), secrets.ErrSecretTooLarge, 0)
}
