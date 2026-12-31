// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	server "go.tbhb.dev/afakt/internal/httpapi/secrets"
	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/ownership"
	"go.tbhb.dev/afakt/internal/platform/testutil/apitest"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
	sdk "go.tbhb.dev/afakt/sdk/go"
	client "go.tbhb.dev/afakt/sdk/go/secrets"
)

const (
	project = "project_01kc000000e008000000000001"
	// The made-up values that must show nowhere after they're sent. They're put together
	// here, so that no scanner takes them for real ones.
	madeUp      = "MADEUPforthistest0123456789abcdefghijklmnop"
	githubToken = "github_" + "pat_" + madeUp
	claudeToken = "sk-ant-" + "oat01-" + madeUp

	work      = "work"
	dryRun    = "dryRun=true"
	unknown   = "UnknownType"
	taken     = "SecretExists"
	tooLong   = "SecretTooLarge"
	cancelled = "Cancelled"
	seeTheLog = "log"
)

// auditLog stands in for the module audit, which keeps no entry of secrets yet.
type auditLog struct{}

func (auditLog) AppendSecretAudit(context.Context, audit.Entry) error { return nil }

func (auditLog) HasSecretCreation(context.Context, string) (bool, error) { return false, nil }

type serverLock struct{}

func (serverLock) Held(context.Context) error { return nil }

func (serverLock) Release() error { return nil }

// fixture is the handler on a server's socket, with what it wrote.
type fixture struct {
	api      *client.ClientWithResponses
	log      *apitest.Log
	database string
	answers  *bytes.Buffer
}

// module starts the module of secrets on a database of its own.
func module(tb testing.TB, log *slog.Logger, database string) *afaktserver.Module {
	tb.Helper()

	folder := tb.TempDir()
	keyFile := filepath.Join(folder, "key")
	key := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte("k"), 32))

	err := os.WriteFile(keyFile, []byte(key+"\n"), 0o600)
	if err != nil {
		tb.Fatal(err)
	}

	opened, err := sqlite.Open(tb.Context(), database, afaktserver.Migrations())
	if err != nil {
		tb.Fatal(err)
	}

	tb.Cleanup(func() { _ = opened.Close() })

	started, err := afaktserver.New(afaktserver.Deps{
		DB: opened.For("secrets"), DeploymentID: opened.DeploymentID, Audit: auditLog{},
		Hold:    ownership.Hold{Lock: serverLock{}, Path: "", Sole: true},
		KeyFile: keyFile, Folder: folder, Home: "", Log: log,
	})
	if err != nil {
		tb.Fatal(err)
	}

	err = started.Start(tb.Context())
	if err != nil {
		tb.Fatal(err)
	}

	return started
}

func handler(tb testing.TB, log *slog.Logger, manager secrets.Manager) *server.Handler {
	tb.Helper()

	made, err := server.New(server.Deps{Log: log, Secrets: manager, ProjectID: project})
	if err != nil {
		tb.Fatal(err)
	}

	return made
}

// serve puts the handler of manager on a socket, with a client of it.
func serve(
	tb testing.TB, log *apitest.Log, manager secrets.Manager, options httpserver.Options,
) *client.ClientWithResponses {
	tb.Helper()

	mux := http.NewServeMux()
	handler(tb, log.Logger(), manager).RegisterHTTP(mux)

	transport := apitest.Serve(tb, log.Logger(), mux, options)

	api, err := client.NewClientWithResponses(
		transport.URL(), client.WithHTTPClient(transport),
	)
	if err != nil {
		panic(err) // nilaway doesn\'t see that t.Fatal ends the test
	}

	return api
}

// start puts the handler with the module of secrets on a socket.
func start(t *testing.T) fixture {
	t.Helper()

	var options httpserver.Options

	log, database := new(apitest.Log), sqlitetest.Path(t)

	return fixture{
		api:      serve(t, log, module(t, log.Logger(), database).Facade(), options),
		log:      log,
		database: database,
		answers:  new(bytes.Buffer),
	}
}

// create sends a new secret as the text of a body, which the client doesn't check.
func (f fixture) create(
	t *testing.T, query, body string,
) (*client.CreateSecretResponse, *sdk.Error) {
	t.Helper()

	answer, err := f.api.CreateSecretWithBodyWithResponse(t.Context(), nil, "application/json",
		strings.NewReader(body), func(_ context.Context, request *http.Request) error {
			request.URL.RawQuery = query

			return nil
		})

	refused, isRefusal := errors.AsType[*sdk.Error](err)

	if isRefusal {
		f.answers.Write(refused.Body)

		return nil, refused
	}

	answer = must(answer, err)

	f.answers.Write(answer.Body)
	fmt.Fprint(f.answers, answer.HTTPResponse.Header)

	return answer, nil
}

// must returns an answer of the client, which has one when it has no error.
func must[T any](answer *T, err error) *T {
	if err != nil || answer == nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	return answer
}

// hidden fails the test if a value shows in an answer, the log, or the database's file.
func (f fixture) hidden(t *testing.T) {
	t.Helper()

	stored, err := os.ReadFile(f.database)
	if err != nil {
		t.Fatal(err)
	}

	for where, text := range map[string]string{
		"an answer": f.answers.String(), "the log": f.log.String(), "the database": string(stored),
	} {
		for _, value := range []string{
			madeUp, base64.StdEncoding.EncodeToString([]byte(madeUp)),
		} {
			if strings.Contains(text, value) {
				t.Errorf("%s has a value: %s", where, text)
			}
		}
	}
}

func newSecret(name, kind, data string) string {
	return `{"name":"` + name + `","type":"` + kind + `","data":` + data + `}`
}

func tokenData(token string) string { return `{"token":"` + token + `"}` }

// stores sends a new secret, which the server has to take.
func (f fixture) stores(t *testing.T, body string) (client.Secret, http.Header) {
	t.Helper()

	answer, refused := f.create(t, "", body)
	if answer == nil || answer.JSON201 == nil {
		panic(refused) // nilaway doesn't see that t.Fatal ends the test
	}

	return *answer.JSON201, answer.HTTPResponse.Header
}

// reads lists the secrets and gets the one with the ID, and returns the listed names.
func (f fixture) reads(t *testing.T, secretID, name string) []string {
	t.Helper()

	list := must(f.api.ListSecretsWithResponse(t.Context()))
	if list.JSON200 == nil {
		t.Fatal(string(list.Body))
	}

	names := make([]string, 0, 2)
	for _, one := range list.JSON200.Secrets {
		names = append(names, one.Name)
	}

	one := must(f.api.GetSecretWithResponse(t.Context(), secretID))
	if one.JSON200 == nil || one.JSON200.Name != name {
		t.Errorf("get: %s", one.Body)
	}

	f.answers.Write(list.Body)
	f.answers.Write(one.Body)

	return names
}

// storesUnchecked saves a sign-in, which only claude itself could check, and asks in a dry
// run whether another secret could be saved.
func (f fixture) storesUnchecked(t *testing.T) {
	t.Helper()

	claude, _ := f.stores(t, `{"name":"claude","type":"claude-code-oauth-token",`+
		`"skipCheck":true,"data":`+tokenData(claudeToken)+`}`)
	if claude.State != client.SecretStateUnchecked ||
		claude.Expiry != client.SecretExpiryEstimated || claude.ExpiresAt == nil {
		t.Errorf("sign-in: %+v", claude)
	}

	dry, refused := f.create(t, dryRun, `{"name":"other","type":"github-token"}`)
	if dry == nil || dry.JSON200 == nil || dry.JSON200.Tool != "" {
		t.Errorf("dry run: %v", refused)
	}
}

// A person saves a GitHub token and a sign-in, and finds their records.
func TestPersonStoresSecrets(t *testing.T) {
	t.Parallel()

	stored := start(t)

	record, header := stored.stores(t, newSecret(work, "github-token", tokenData(githubToken)))

	want := client.Secret{
		Id: record.Id, Name: work, Type: "github-token", Version: 1, Revision: 1,
		State: client.SecretStateReady, Expiry: client.SecretExpiryUnknown,
		CreatedAt: record.CreatedAt, ExpiresAt: nil, RotatedAt: nil, StateReason: nil,
	}
	if record != want || record.CreatedAt == "" ||
		header.Get("Location") != "/api/v1/secrets/"+record.Id ||
		header.Get("Cache-Control") != "no-store" {
		t.Errorf("record %+v, header %v", record, header)
	}

	stored.storesUnchecked(t)

	names := stored.reads(t, record.Id, work)
	if !slices.Equal(names, []string{"claude", work}) {
		t.Errorf("list: %v", names)
	}

	stored.hidden(t)
}

func TestEmptyListIsAnArray(t *testing.T) {
	t.Parallel()

	list := must(start(t).api.ListSecretsWithResponse(t.Context()))
	if strings.TrimSpace(string(list.Body)) != `{"secrets":[]}` {
		t.Errorf("list: %s", list.Body)
	}
}

type refusal struct {
	query, body string
	status      int
	code        string
}

func invalidBodies() []refusal {
	const invalid = "InvalidRequest"

	good := tokenData(githubToken)
	fields := make([]string, 17)

	for i := range fields {
		fields[i] = `"f` + strconv.Itoa(i) + `":"` + madeUp + `"`
	}

	bodies := []string{
		``, `[]`, `null`, `"` + madeUp + `"`, `{`,
		newSecret(work, "github-token", good) + `{}`,
		newSecret(work, "github-token", good) + ` ` + madeUp,
		`{"name":"work","type":"github-token","data":` + good + `,"` + madeUp + `":1}`,
		`{"Name":"work","type":"github-token","data":` + good + `}`,
		`{"name":"work","name":"work","type":"github-token","data":` + good + `}`,
		`{"type":"github-token","data":` + good + `}`,
		`{"name":"work","data":` + good + `}`,
		`{"name":null,"type":"github-token","data":` + good + `}`,
		`{"name":1,"type":"github-token","data":` + good + `}`,
		`{"name":"work","type":"github-token","skipCheck":null,"data":` + good + `}`,
		`{"name":"work","type":"github-token","skipCheck":"` + madeUp + `","data":` + good + `}`,
		newSecret(work, "github-token", `null`),
		newSecret(work, "github-token", `"`+madeUp+`"`),
		newSecret(work, "github-token", `["`+madeUp+`"]`),
		newSecret(work, "github-token", `{"token":"a","token":"`+madeUp+`"}`),
		newSecret(work, "github-token", `{"token":"`+madeUp+"\xff"+`"}`),
		newSecret(work, "github-token", `{"token":"`+madeUp+`\ud800"}`),
		newSecret(work, "github-token", `{"token":`+madeUp+`}`),
		newSecret(work, "github-token", `{`+strings.Join(fields, ",")+`}`),
		newSecret(strings.Repeat("a", 257), "github-token", good),
		newSecret(work, strings.Repeat("a", 257), good),
		`{"name":"work","type":"github-token"}`, // Only a dry run has no data.
	}

	refusals := make([]refusal, 0, len(bodies)+5)
	for _, body := range bodies {
		refusals = append(refusals, refusal{"", body, http.StatusBadRequest, invalid})
	}

	whole := newSecret(work, "github-token", good)

	return append(refusals,
		refusal{dryRun, whole, http.StatusBadRequest, invalid},
		refusal{"dryRun=false", whole, http.StatusBadRequest, invalid},
		refusal{"dry_run=true", whole, http.StatusBadRequest, invalid},
		refusal{"dryRun=true&x=1", `{"name":"a","type":"github-token"}`, 400, invalid},
		refusal{"", whole + strings.Repeat(" ", 64<<10), 413, "RequestTooLarge"},
	)
}

func refusedByTheModule() []refusal {
	const (
		unprocessable = http.StatusUnprocessableEntity
		value         = "ValueInvalid"
	)

	good := tokenData(githubToken)

	return []refusal{
		{"", newSecret("Work", "github-token", good), unprocessable, "InvalidName"},
		{"", newSecret(work, "no-such-type", good), unprocessable, unknown},
		{"", newSecret(work, "../"+madeUp, good), unprocessable, unknown},
		{"", newSecret(work, "", good), unprocessable, unknown},
		{dryRun, `{"name":"a","type":"no-such-type"}`, unprocessable, unknown},
		{
			"",
			newSecret(work, "gemini-api-key", `{"apiKey":"`+madeUp+`"}`),
			422,
			"TypeUnavailable",
		},
		{"", newSecret(work, "github-token", `{}`), unprocessable, value},
		{"", newSecret(work, "github-token", `{"token":null}`), unprocessable, value},
		{"", newSecret(work, "github-token", `{"token":""}`), unprocessable, value},
		{"", newSecret(work, "github-token", `{"token":9417305}`), unprocessable, value},
		{"", newSecret(work, "github-token", `{"`+madeUp+`":1}`), unprocessable, value},
		{"", newSecret(work, "github-token", tokenData(madeUp)), unprocessable, value},
		{
			"", `{"name":"work","type":"github-token","skipCheck":true,"data":` + good + `}`,
			unprocessable, value,
		},
		{"", newSecret("taken", "github-token", good), http.StatusConflict, taken},
		{dryRun, `{"name":"taken","type":"github-token"}`, 409, taken},
		// Each fits the schema and the body's limit, and encodes to more than 32 KiB.
		{
			"", newSecret(work, "github-token", tokenData(strings.Repeat("x", 32765))),
			http.StatusRequestEntityTooLarge, tooLong,
		},
	}
}

// Each refusal has its status and code, quotes no value, and stores nothing.
func TestNewSecretRefusals(t *testing.T) {
	t.Parallel()

	stored := start(t)

	_, refused := stored.create(t, "", newSecret("taken", "github-token", tokenData(githubToken)))
	if refused != nil {
		t.Fatal(refused)
	}

	for _, test := range append(invalidBodies(), refusedByTheModule()...) {
		_, refused := stored.create(t, test.query, test.body)
		if refused == nil || refused.Status != test.status || refused.Problem.Code != test.code {
			t.Errorf("?%s %.200s: got %v, want %d %s",
				test.query, test.body, refused, test.status, test.code)
		}
	}

	list := must(stored.api.ListSecretsWithResponse(t.Context()))
	if list.JSON200 == nil || len(list.JSON200.Secrets) != 1 {
		t.Errorf("a refusal stored something: %s", list.Body)
	}

	stored.hidden(t)
}

func TestUnknownSecretIsNotFound(t *testing.T) {
	t.Parallel()

	stored := start(t)

	for _, secretID := range []string{secrets.NewID(time.Now(), [10]byte{}), "junk", project} {
		_, err := stored.api.GetSecretWithResponse(t.Context(), secretID)

		refused, ok := errors.AsType[*sdk.Error](err)
		if !ok || refused.Status != http.StatusNotFound ||
			refused.Problem.Code != "SecretNotFound" {
			t.Errorf("%s: %v", secretID, err)
		}
	}
}

// fake is a module that answers each call with what the test gives it.
type fake struct {
	call func(ctx context.Context, asked secrets.NewSecret) (secrets.Secret, error)
}

func (f fake) List(ctx context.Context) ([]secrets.Secret, error) {
	var none secrets.NewSecret

	_, err := f.call(ctx, none)

	return nil, err
}

func (f fake) View(ctx context.Context, _ string) (secrets.Secret, error) {
	var none secrets.NewSecret

	return f.call(ctx, none)
}

func (f fake) Prepare(ctx context.Context, record secrets.Secret, skip bool) (string, error) {
	var asked secrets.NewSecret

	asked.Record, asked.SkipCheck = record, skip
	_, err := f.call(ctx, asked)

	return "/usr/bin/claude", err
}

func (f fake) Create(ctx context.Context, asked secrets.NewSecret) (secrets.Secret, error) {
	return f.call(ctx, asked)
}

func failing(err error) fake {
	return fake{func(context.Context, secrets.NewSecret) (secrets.Secret, error) {
		var none secrets.Secret

		return none, err
	}}
}

func failure(code secrets.Code, detail string) error {
	return &secrets.Error{Code: code, Detail: detail}
}

type moduleError struct {
	err          error
	status       int
	code, detail string
}

func moduleErrors() []moduleError {
	const (
		unprocessable = http.StatusUnprocessableEntity
		unavailable   = http.StatusServiceUnavailable
		storeDown     = "SecretStoreUnavailable"
		internal      = "InternalError"
	)

	wrapped := fmt.Errorf("create secret: %w: %w",
		secrets.ErrSecretStoreUnavailable, context.Canceled)

	return []moduleError{
		{secrets.ErrNotFound, 404, "SecretNotFound", "no such secret"},
		{secrets.ErrNameTaken, 409, taken, "another secret"},
		{secrets.ErrSecretTooLarge, 413, tooLong, "size limit"},
		{secrets.ErrSignInTooLarge, 413, tooLong, "can't hold a sign-in"},
		{secrets.ErrInvalidName, unprocessable, "InvalidName", "1 to 63"},
		{secrets.ErrUnknownType, unprocessable, unknown, "no such secret type"},
		{secrets.ErrTypeUnavailable, unprocessable, "TypeUnavailable", "no provider"},
		{failure(secrets.ValueInvalid, ""), unprocessable, "ValueInvalid", "whole secret"},
		{failure(secrets.ValueInvalid, "token: Required"), 422, "ValueInvalid", "token: Required"},
		{failure(secrets.ValueRefused, ""), unprocessable, "ValueRefused", "vendor"},
		{failure(secrets.ToolMissing, ""), unprocessable, "ToolMissing", "installed"},
		{failure(secrets.ToolUntested, ""), unprocessable, "ToolUntested", "version"},
		{failure(secrets.ToolFailed, ""), unprocessable, "ToolFailed", "tool failed"},
		{failure(secrets.CheckFailed, ""), http.StatusBadGateway, "CheckFailed", "check"},
		{failure(secrets.Timeout, ""), http.StatusGatewayTimeout, "Timeout", "too long"},
		{failure(secrets.Cancelled, ""), unavailable, cancelled, "cancelled"},
		{failure(secrets.Internal, ""), 500, internal, seeTheLog},
		{io.ErrUnexpectedEOF, 500, internal, seeTheLog},
		{secrets.ErrDatabaseUnavailable, 500, internal, seeTheLog},
		{secrets.ErrAuditUnavailable, unavailable, "AuditUnavailable", "audit log"},
		{secrets.ErrSecretStoreLocked, unavailable, "SecretStoreLocked", "locked"},
		{secrets.ErrSecretStoreUnanswered, unavailable, "SecretStoreUnanswered", "in time"},
		{secrets.ErrSecretStoreDenied, unavailable, "SecretStoreDenied", "refused access"},
		{wrapped, unavailable, cancelled, "cancelled"},
		{context.DeadlineExceeded, http.StatusGatewayTimeout, "Timeout", "too long"},
		{secrets.ErrNoSecretStore, unavailable, storeDown, "--secrets-key-file"},
		{secrets.ErrPostgres, unavailable, storeDown, "PostgreSQL"},
		{secrets.ErrSecretStoreUnavailable, unavailable, storeDown, "see the server's log"},
	}
}

// Each error of the module has main's status, code, and detail. Only a failure of the
// server is logged, with its cause.
func TestModuleErrors(t *testing.T) {
	t.Parallel()

	var options httpserver.Options

	for _, test := range moduleErrors() {
		log := new(apitest.Log)
		api := serve(t, log, failing(test.err), options)
		stored := fixture{api: api, log: log, database: "", answers: new(bytes.Buffer)}

		_, refused := stored.create(t, "", newSecret(work, "github-token", tokenData(githubToken)))
		if refused == nil || refused.Status != test.status || refused.Problem.Code != test.code ||
			!strings.Contains(refused.Problem.Detail, test.detail) {
			t.Errorf("%v: got %v, want %d %s %q", test.err, refused,
				test.status, test.code, test.detail)
		}

		logged := test.status >= http.StatusInternalServerError && test.code != cancelled
		if strings.Contains(log.String(), test.err.Error()) != logged ||
			strings.Contains(log.String(), madeUp) {
			t.Errorf("%v: log %q", test.err, log.String())
		}
	}
}

func TestModuleErrorsOfReads(t *testing.T) {
	t.Parallel()

	var options httpserver.Options

	api := serve(t, new(apitest.Log), failing(secrets.ErrSecretStoreUnavailable), options)

	_, listErr := api.ListSecretsWithResponse(t.Context())
	_, getErr := api.GetSecretWithResponse(t.Context(), "junk")

	for _, err := range []error{listErr, getErr} {
		refused, ok := errors.AsType[*sdk.Error](err)
		if !ok || refused.Problem.Code != "SecretStoreUnavailable" {
			t.Error(err)
		}
	}
}

// slowCreate notes what it gets, and takes longer than the server's timeouts.
type slowCreate struct {
	got  secrets.NewSecret
	left time.Duration
}

func (s *slowCreate) create(
	ctx context.Context, asked secrets.NewSecret,
) (secrets.Secret, error) {
	s.got = asked

	if deadline, set := ctx.Deadline(); set {
		s.left = time.Until(deadline)
	}

	select {
	case <-ctx.Done():
	case <-time.After(600 * time.Millisecond):
	}

	return asked.Record, ctx.Err()
}

// A vendor's check takes longer than the server gives other requests.
func TestNewSecretOutlastsTheServersTimeouts(t *testing.T) {
	t.Parallel()

	var (
		options httpserver.Options
		slow    slowCreate
	)

	options.ReadTimeout, options.WriteTimeout = 200*time.Millisecond, 200*time.Millisecond
	sent := fixture{
		api: serve(t, new(apitest.Log), fake{slow.create}, options), log: nil, database: "",
		answers: new(bytes.Buffer),
	}

	sent.stores(t, newSecret(work, "github-token", tokenData(githubToken)))

	if slow.left < 170*time.Second || slow.left > 3*time.Minute {
		t.Errorf("the module has %s", slow.left)
	}

	got := slow.got
	if got.Data.Text("token") != githubToken || got.SkipCheck ||
		got.Record.ProjectID != project || got.Record.Type != secrets.GitHubToken ||
		got.Actor != "uid:"+strconv.Itoa(os.Geteuid()) {
		t.Errorf("the module got %+v", got)
	}
}

// Without a server that knows its caller, as over TCP, no route answers.
func TestUnknownCallerIsRefused(t *testing.T) {
	t.Parallel()

	called := fake{func(context.Context, secrets.NewSecret) (secrets.Secret, error) {
		t.Error("the module got a call")

		var none secrets.Secret

		return none, nil
	}}
	mux := http.NewServeMux()
	handler(t, slog.New(slog.DiscardHandler), called).RegisterHTTP(mux)

	open := httptest.NewServer(mux)
	t.Cleanup(open.Close)

	for _, route := range []string{
		"GET /api/v1/secrets", "GET /api/v1/secrets/junk", "POST /api/v1/secrets",
	} {
		method, path, _ := strings.Cut(route, " ")

		request, err := http.NewRequestWithContext(t.Context(), method, open.URL+path,
			strings.NewReader(newSecret(work, "github-token", tokenData(githubToken))))
		if err != nil {
			panic(err) // nilaway doesn\'t see that t.Fatal ends the test
		}

		answer, err := open.Client().Do(request)
		if err != nil {
			panic(err) // nilaway doesn't see that t.Fatal ends the test
		}

		body, err := io.ReadAll(answer.Body)

		err = errors.Join(err, answer.Body.Close())
		if err != nil {
			t.Fatal(err)
		}

		if answer.StatusCode != http.StatusForbidden ||
			!strings.Contains(string(body), `"NotAllowed"`) {
			t.Errorf("%s: %d %s", route, answer.StatusCode, body)
		}
	}
}

func TestNewRefusesMissingDeps(t *testing.T) {
	t.Parallel()

	log := slog.New(slog.DiscardHandler)

	for name, deps := range map[string]server.Deps{
		"log":     {Log: nil, Secrets: failing(nil), ProjectID: project},
		"secrets": {Log: log, Secrets: nil, ProjectID: project},
		"project": {Log: log, Secrets: failing(nil), ProjectID: ""},
	} {
		made, err := server.New(deps)
		if err == nil || made != nil {
			t.Errorf("New took Deps without a %s", name)
		}
	}
}
