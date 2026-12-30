// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package api_test

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/api/secrets/v1/data"
	server "go.tbhb.dev/afakt/internal/httpapi/secrets"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/common"
	"go.tbhb.dev/afakt/sdk/go/secrets"
)

const (
	secretID   = "secret_a"
	secretName = "claude-primary"
	secretType = "claude-code-oauth-token" //nolint:gosec // Test secret type name.
	// What the test sends as a secret's data, which has to reach the server as it is.
	madeUp = `{"token":"made-up"}`
)

// onSocket answers on a Unix socket with a generated server, and returns the SDK's client for it.
func onSocket(t *testing.T, handler http.Handler) *sdk.Client {
	t.Helper()

	folder, err := shortFolder()
	if err != nil {
		t.Fatal(err)
	}

	socket := filepath.Join(folder, "s")

	listener, err := new(net.ListenConfig).Listen(t.Context(), "unix", socket)
	if err != nil {
		t.Fatal(err)
	}

	answering := httptest.NewUnstartedServer(handler)
	answering.Listener = listener
	answering.Start()
	t.Cleanup(func() {
		answering.Close()

		_ = os.RemoveAll(folder)
	})

	transport, err := sdk.New(sdk.Config{
		Address:   "",
		Socket:    socket,
		CheckPeer: func(*net.UnixConn) error { return nil },
		Timeout:   0,
		MaxAnswer: 0,
	})
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	return transport
}

// fakeSecrets is a server with one secret. It notes what each operation got.
type fakeSecrets struct {
	server.StrictServerInterface // Nil, because answer replaces each of its methods.

	got []string
}

func record() secrets.Secret {
	var one secrets.Secret

	one.Id, one.Name, one.Type = secretID, secretName, secretType
	one.State, one.Expiry = secrets.SecretStateReady, secrets.SecretExpiryNone

	return one
}

// answer takes the place of the methods, after the generated server has decoded the request into its object.
func (f *fakeSecrets) answer(server.StrictHandlerFunc, string) server.StrictHandlerFunc {
	return func(_ context.Context, _ http.ResponseWriter, _ *http.Request, request any) (any, error) {
		switch request := request.(type) {
		case server.ListSecretsRequestObject:
			f.got = append(f.got, "secrets")

			return server.ListSecrets200JSONResponse{Secrets: []secrets.Secret{record()}}, nil
		case server.CreateSecretRequestObject:
			return f.create(request), nil
		case server.GetSecretRequestObject:
			return f.view(request.Id), nil
		default:
			return nil, fmt.Errorf("%w: %T", errors.ErrUnsupported, request)
		}
	}
}

func (f *fakeSecrets) create(request server.CreateSecretRequestObject) any {
	asked := request.Body
	dryRun := request.Params.DryRun != nil && *request.Params.DryRun
	f.got = append(f.got, "new secret", asked.Name, asked.Type, strconv.FormatBool(dryRun))

	if asked.Data != nil {
		f.got = append(f.got, string(*asked.Data))
	}

	switch {
	case dryRun:
		return server.CreateSecret200JSONResponse{Tool: "/usr/bin/claude"}
	case asked.Name != secretName:
		var taken server.CreateSecretdefaultApplicationProblemPlusJSONResponse

		taken.StatusCode, taken.Body.Code = http.StatusConflict, "SecretExists"
		taken.Body.Detail = "another secret has this name"

		return taken
	default:
		return server.CreateSecret201JSONResponse{
			Body:    record(),
			Headers: server.CreateSecret201ResponseHeaders{Location: "/api/v1/secrets/" + secretID},
		}
	}
}

func (f *fakeSecrets) view(id string) any {
	f.got = append(f.got, "secret", id)

	if id != secretID {
		var missing server.GetSecretdefaultApplicationProblemPlusJSONResponse

		missing.StatusCode, missing.Body.Code = http.StatusNotFound, "SecretNotFound"
		missing.Body.Detail = "no such secret"

		return missing
	}

	return server.GetSecret200JSONResponse(record())
}

func secretsClient(t *testing.T, handlers *fakeSecrets) *secrets.ClientWithResponses {
	t.Helper()

	transport := onSocket(t, server.HandlerFromMux(
		server.NewStrictHandler(handlers, []server.StrictMiddlewareFunc{handlers.answer}),
		http.NewServeMux(),
	))

	client, err := secrets.NewClientWithResponses(
		transport.URL(),
		secrets.WithHTTPClient(transport),
	)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	return client
}

func newSecret(name string) secrets.NewSecret {
	raw := common.HiddenJSON(madeUp)

	return secrets.NewSecret{
		Name:      name,
		Type:      secretType,
		Data:      &raw,
		SkipCheck: nil,
	}
}

// makes calls the operation that creates a secret, first as a dry run.
func makes(ctx context.Context, t *testing.T, client *secrets.ClientWithResponses) {
	t.Helper()

	dryRun := true
	asked := newSecret(secretName)
	asked.Data = nil

	ready, err := client.CreateSecretWithResponse(
		ctx, &secrets.CreateSecretParams{DryRun: &dryRun}, asked,
	)
	if err != nil || ready.JSON200.Tool != "/usr/bin/claude" {
		t.Fatalf("dry run: %v", err)
	}

	created, err := client.CreateSecretWithResponse(
		ctx, &secrets.CreateSecretParams{DryRun: nil}, newSecret(secretName),
	)
	if err != nil || created.JSON201.Id != secretID ||
		created.Headers201.Location != "/api/v1/secrets/"+secretID {
		t.Fatalf("create: %v", err)
	}
}

func TestSecretOperations(t *testing.T) {
	t.Parallel()

	handlers := &fakeSecrets{StrictServerInterface: nil, got: nil}
	client, ctx := secretsClient(t, handlers), t.Context()

	list, err := client.ListSecretsWithResponse(ctx)
	if err != nil || len(list.JSON200.Secrets) != 1 || list.JSON200.Secrets[0].Name != secretName {
		t.Fatalf("list: %v", err)
	}

	got, err := client.GetSecretWithResponse(ctx, secretID)
	if err != nil || got.JSON200.Type != secretType {
		t.Fatalf("get: %v", err)
	}

	makes(ctx, t, client)

	want := []string{
		"secrets", "secret", secretID,
		"new secret", secretName, secretType, "true",
		"new secret", secretName, secretType, "false", madeUp,
	}
	if !slices.Equal(handlers.got, want) {
		t.Errorf("the server got %q", handlers.got)
	}
}

func TestSecretProblems(t *testing.T) {
	t.Parallel()

	client, ctx := secretsClient(t, &fakeSecrets{StrictServerInterface: nil, got: nil}), t.Context()

	_, err := client.GetSecretWithResponse(ctx, "secret_b")

	problem, isProblem := errors.AsType[*sdk.Error](err)
	if !isProblem || problem.Status != http.StatusNotFound ||
		problem.Error() != "SecretNotFound: no such secret" {
		t.Fatalf("get: %v", err)
	}

	_, err = client.CreateSecretWithResponse(
		ctx, &secrets.CreateSecretParams{DryRun: nil}, newSecret("taken"),
	)

	problem, isProblem = errors.AsType[*sdk.Error](err)
	if !isProblem || problem.Status != http.StatusConflict ||
		problem.Problem.Code != "SecretExists" {
		t.Errorf("create: %v", err)
	}
}

func TestNewSecretHidesData(t *testing.T) {
	t.Parallel()

	skipCheck := true
	asked := newSecret(secretName)
	asked.SkipCheck = &skipCheck

	const value = "made-up"

	for verb, got := range map[string]string{
		"%v":  fmt.Sprintf("%v", asked),
		"%+v": fmt.Sprintf("%+v", asked),
		"%#v": fmt.Sprintf("%#v", asked),
	} {
		if strings.Contains(got, value) || !strings.Contains(got, "[secret]") {
			t.Errorf("%s: got %q", verb, got)
		}
	}

	for name, makeHandler := range map[string]func(*bytes.Buffer) slog.Handler{
		"text": func(buf *bytes.Buffer) slog.Handler { return slog.NewTextHandler(buf, nil) },
		"json": func(buf *bytes.Buffer) slog.Handler { return slog.NewJSONHandler(buf, nil) },
	} {
		var buf bytes.Buffer

		slog.New(makeHandler(&buf)).Info("create secret", "request", asked)

		if strings.Contains(buf.String(), value) || !strings.Contains(buf.String(), "[secret]") {
			t.Errorf("slog %s: got %q", name, buf.String())
		}
	}
}

// Each kind of secret has a data schema named in lowercase with dashes and a CamelCase definition.
func TestSecretDataSchemas(t *testing.T) {
	t.Parallel()

	wantDefs := map[string]string{
		"agy-login.json":               "AgyLogin",
		"anthropic-api-key.json":       "AnthropicAPIKey",
		"claude-code-oauth-token.json": "ClaudeCodeOAuthToken", //nolint:gosec // Schema file name.
		"codex-login.json":             "CodexLogin",
		"gemini-api-key.json":          "GeminiAPIKey",
		"github-app.json":              "GitHubApp",
		"github-packages-token.json":   "GitHubPackagesToken",
		"github-token.json":            "GitHubToken",
		"openai-api-key.json":          "OpenAIAPIKey",
		"ssh-key.json":                 "SSHKey",
	}

	files, err := fs.Glob(data.Schemas, "*.json")
	if err != nil || len(files) != len(wantDefs) {
		t.Fatalf("got %q, %v", files, err)
	}

	for _, file := range files {
		var schema struct {
			ID   string                    `json:"$id"`
			Defs map[string]jsontext.Value `json:"$defs"`
		}

		text, err := data.Schemas.ReadFile(file)
		if err == nil {
			err = json.Unmarshal(text, &schema)
		}

		wantDef, known := wantDefs[file]
		if err != nil || !known ||
			schema.ID != "https://schemas.afakt.dev/secrets/v1/data/"+file ||
			!slices.Equal(slices.Collect(maps.Keys(schema.Defs)), []string{wantDef}) {
			t.Errorf(
				"%s: $id %q, defs %v, %v",
				file,
				schema.ID,
				slices.Collect(maps.Keys(schema.Defs)),
				err,
			)
		}
	}
}
