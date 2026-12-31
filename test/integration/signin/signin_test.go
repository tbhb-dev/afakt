// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package signin_test runs the modules of secrets and models behind their handlers, as one
// server does: a person stores a token and a sign-in, and makes an LLM profile.
package signin_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	modelsapi "go.tbhb.dev/afakt/internal/httpapi/models"
	secretsapi "go.tbhb.dev/afakt/internal/httpapi/secrets"
	"go.tbhb.dev/afakt/internal/modules/audit"
	modelsserver "go.tbhb.dev/afakt/internal/modules/models/afaktserver"
	secretsserver "go.tbhb.dev/afakt/internal/modules/secrets/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/ownership"
	"go.tbhb.dev/afakt/internal/platform/testutil/apitest"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
	"go.tbhb.dev/afakt/sdk/go/common"
	"go.tbhb.dev/afakt/sdk/go/models"
	"go.tbhb.dev/afakt/sdk/go/secrets"
)

const (
	project = "project_01kc000000e008000000000001"
	// Made-up values, put together so that no scanner takes them for real ones.
	madeUp      = "MADEUPforthistest0123456789abcdefghijklmnop"
	githubToken = "github_" + "pat_" + madeUp
	claudeToken = "sk-ant-" + "oat01-" + madeUp
)

// auditLog stands in for the module audit, which keeps no entry of secrets yet.
type auditLog struct{}

func (auditLog) AppendSecretAudit(context.Context, audit.Entry) error { return nil }

func (auditLog) HasSecretCreation(context.Context, string) (bool, error) { return false, nil }

type serverLock struct{}

func (serverLock) Held(context.Context) error { return nil }

func (serverLock) Release() error { return nil }

// must returns a value that has no error.
func must[T any](value *T, err error) *T {
	if err != nil || value == nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	return value
}

// routes wires both modules and their handlers, as a cmd/ package does.
func routes(t *testing.T, log *apitest.Log, database string) *http.ServeMux {
	t.Helper()

	folder := t.TempDir()
	keyFile := filepath.Join(folder, "key")
	key := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte("k"), 32))

	err := os.WriteFile(keyFile, []byte(key+"\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	opened := must(sqlite.Open(
		t.Context(), database, secretsserver.Migrations(), modelsserver.Migrations(),
	))
	t.Cleanup(func() { _ = opened.Close() })

	stored := must(secretsserver.New(secretsserver.Deps{
		DB: opened.For("secrets"), DeploymentID: opened.DeploymentID, Audit: auditLog{},
		Hold:    ownership.Hold{Lock: serverLock{}, Path: "", Sole: true},
		KeyFile: keyFile, Folder: folder, Home: "", Log: log.Logger(),
	}))

	err = stored.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	profiles := must(modelsserver.New(modelsserver.Deps{
		DB: opened.For("models"), Secrets: stored.ForGateway(), ProjectID: project,
		Log: log.Logger(),
	}))

	forSecrets := must(secretsapi.New(secretsapi.Deps{
		Log: log.Logger(), Secrets: stored.Facade(), ProjectID: project,
	}))
	forModels := must(modelsapi.New(modelsapi.Deps{
		Log: log.Logger(), Profiles: profiles.Facade(), ProjectID: project,
	}))

	mux := http.NewServeMux()
	forSecrets.RegisterHTTP(mux)
	forModels.RegisterHTTP(mux)

	return mux
}

// store saves a secret through the API.
func store(
	t *testing.T, api *secrets.ClientWithResponses, name, kind, token string, skipCheck bool,
) string {
	t.Helper()

	data := common.HiddenJSON(`{"token":"` + token + `"}`)
	asked := secrets.NewSecret{Name: name, Type: kind, Data: &data, SkipCheck: &skipCheck}

	answer := must(api.CreateSecretWithResponse(t.Context(), nil, asked))
	if answer.JSON201 == nil {
		panic(string(answer.Body)) // nilaway doesn't see that t.Fatal ends the test
	}

	return answer.JSON201.Id
}

func TestPersonMakesAProfileFromAStoredSignIn(t *testing.T) {
	t.Parallel()

	var options httpserver.Options

	log, database := new(apitest.Log), sqlitetest.Path(t)
	transport := apitest.Serve(t, log.Logger(), routes(t, log, database), options)
	secretsClient := must(secrets.NewClientWithResponses(
		transport.URL(), secrets.WithHTTPClient(transport),
	))
	modelsClient := must(models.NewClientWithResponses(
		transport.URL(), models.WithHTTPClient(transport),
	))

	store(t, secretsClient, "work", "github-token", githubToken, false)
	signIn := store(t, secretsClient, "claude", "claude-code-oauth-token", claudeToken, true)

	created := must(modelsClient.CreateLLMProfileWithResponse(t.Context(),
		models.CreateLLMProfileRequest{Provider: "claude-code", Name: "primary", SecretID: signIn}))
	if created.JSON201 == nil {
		t.Fatal(string(created.Body))
	}

	// The view loads the value from the store, which the answer doesn't have.
	seen := must(modelsClient.GetLLMProfileWithResponse(t.Context(), "claude-code:primary"))
	if seen.JSON200 == nil || seen.JSON200.State != models.LLMProfileStateReady ||
		seen.JSON200.SecretName != "claude" {
		t.Errorf("view: %s", seen.Body)
	}

	list := must(secretsClient.ListSecretsWithResponse(t.Context()))

	stored, err := os.ReadFile(filepath.Clean(database))
	if err != nil {
		t.Fatal(err)
	}

	for where, text := range map[string]string{
		"the answers": string(list.Body) + string(seen.Body) + string(created.Body),
		"the log":     log.String(), "the database": string(stored),
	} {
		if strings.Contains(text, madeUp) {
			t.Errorf("%s: a value is there: %s", where, text)
		}
	}
}
