// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/actions"
	"go.tbhb.dev/afakt/internal/modules/secrets/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/ownership"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
)

const (
	project = "project_01kc000000e008000000000001"
	madeUp  = "MADEUPforthistest0123"
	pasted  = "github_pat_" + madeUp // A person pastes it, to save it.
)

// auditLog stands in for the module audit, which keeps no entry of secrets yet.
type auditLog struct{ entries []audit.Entry }

func (l *auditLog) AppendSecretAudit(_ context.Context, entry audit.Entry) error {
	l.entries = append(l.entries, entry)

	return nil
}

func (l *auditLog) HasSecretCreation(_ context.Context, secretID string) (bool, error) {
	return slices.ContainsFunc(l.entries, func(entry audit.Entry) bool {
		return entry.Action == actions.Created() && entry.SecretID == secretID
	}), nil
}

// serverLock is the server's lock, which it has until err says otherwise.
type serverLock struct{ err error }

func (l *serverLock) Held(context.Context) error { return l.err }

func (*serverLock) Release() error { return nil }

// server is what stays of a server between its starts.
type server struct {
	database, keyFile, folder string
	lock                      *serverLock
	log                       *bytes.Buffer
}

func newServer(t *testing.T) server {
	t.Helper()

	keyFile := filepath.Join(t.TempDir(), "key")
	key := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte("k"), 32))

	err := os.WriteFile(keyFile, []byte(key+"\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	return server{
		database: sqlitetest.Path(t), keyFile: keyFile, folder: t.TempDir(),
		lock: &serverLock{nil}, log: &bytes.Buffer{},
	}
}

// deps opens the server's database, as cmd/ does, and returns what the module gets.
func (s server) deps(t *testing.T) afaktserver.Deps {
	t.Helper()

	var none afaktserver.Deps

	opened, err := sqlite.Open(t.Context(), s.database, afaktserver.Migrations())
	if err != nil || opened == nil {
		t.Fatal(err)

		return none // For the nil analyzer.
	}

	t.Cleanup(func() { _ = opened.Close() })

	return afaktserver.Deps{
		DB: opened.For("secrets"), DeploymentID: opened.DeploymentID,
		Audit:   &auditLog{nil},
		Hold:    ownership.Hold{Lock: s.lock, Path: "", Sole: true},
		KeyFile: s.keyFile, Folder: s.folder, Home: "",
		Log: slog.New(slog.NewTextHandler(s.log, nil)),
	}
}

func (s server) start(t *testing.T) *afaktserver.Module {
	t.Helper()

	return started(t, s.deps(t))
}

func started(t *testing.T, deps afaktserver.Deps) *afaktserver.Module {
	t.Helper()

	module, err := afaktserver.New(deps)
	if err != nil || module == nil {
		t.Fatal(err)

		return new(afaktserver.Module) // For the nil analyzer.
	}

	err = module.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	return module
}

// create saves a secret as the server's API will, with the module's own providers.
func create(
	t *testing.T, module *afaktserver.Module, kind secrets.Type, name, value string,
) (secrets.Secret, error) {
	t.Helper()

	var request secrets.NewSecret

	request.Record.ProjectID, request.Record.Name, request.Record.Type = project, name, kind
	request.Data, request.Actor = secrets.TextData(kind.Field(), value), "uid:1000"
	// Only a vendor's tool could check a sign-in.
	request.SkipCheck = kind == secrets.ClaudeCodeOAuthToken

	record, err := module.Creator().Create(t.Context(), request)
	if err != nil {
		return record, errors.Join(err)
	}

	return record, nil
}

func granted(t *testing.T, module *afaktserver.Module, name string) string {
	t.Helper()

	data, err := module.ForWorkloads().GrantWorkload(t.Context(), project, []string{name})
	if err != nil {
		t.Fatal(err)
	}

	return data[name].Text("token")
}

// Safety: a pull of the private image needs a packages token. A GitHub token of another type
// is none.
func TestImagePullNeedsItsToken(t *testing.T) {
	t.Parallel()

	module := newServer(t).start(t)

	_, err := create(t, module, secrets.GitHubToken, "work", pasted)
	if err != nil {
		t.Fatal(err)
	}

	grant, err := module.ForWorkloads().GrantImagePull(t.Context(), project)
	if !errors.Is(err, secrets.ErrNoImageToken) || grant.ID != "" {
		t.Errorf("a pull with no packages token: %q, %v", grant.ID, err)
	}
}

// A person saves a GitHub token, and a workload gets it, also after a restart.
func TestWorkloadGetsAStoredToken(t *testing.T) {
	t.Parallel()

	server := newServer(t)
	module := server.start(t)

	record, err := create(t, module, secrets.GitHubToken, "work", " "+pasted+"\n")
	if err != nil {
		t.Fatal(err)
	}

	if record.State != secrets.Ready || granted(t, module, "work") != pasted {
		t.Errorf("state %s, or another value than the person saved", record.State)
	}

	if value := granted(t, server.start(t), "work"); value != pasted {
		t.Error("after a restart, the workload got another value")
	}

	_, err = module.ForGateway().GrantForProfile(t.Context(), record.ID)
	if !errors.Is(err, secrets.ErrNotAllowed) {
		t.Errorf("a grant for an LLM profile: %v", err)
	}

	stored, err := os.ReadFile(server.database)
	if err != nil {
		t.Fatal(err)
	}

	if bytes.Contains(stored, []byte(pasted)) || strings.Contains(server.log.String(), pasted) {
		t.Error("the database's file or the log has the value")
	}
}

// Safety: only a GitHub token's secret gets a placeholder, and it's never the token.
// Liveness: each request for one gets a new text in the form of a classic token.
func TestWorkloadPlaceholder(t *testing.T) {
	t.Parallel()

	module := newServer(t).start(t)

	_, err := create(t, module, secrets.GitHubToken, "work", pasted)
	if err != nil {
		t.Fatal(err)
	}

	_, err = create(t, module, secrets.ClaudeCodeOAuthToken, "claude",
		"sk-ant-oat01-"+strings.Repeat("MADEUP", 8))
	if err != nil {
		t.Fatal(err)
	}

	grants := module.ForWorkloads()

	for name, want := range map[string]error{
		"work": nil, "claude": secrets.ErrNotAllowed, "nobody": secrets.ErrNotFound,
	} {
		err = grants.CheckWorkloadPlaceholder(t.Context(), project, name)
		if !errors.Is(err, want) {
			t.Errorf("a placeholder for %s: %v, want %v", name, err, want)
		}
	}

	form := regexp.MustCompile(`^ghp_[A-Za-z0-9]{36}$`)
	first := grants.WorkloadPlaceholder(secrets.GitHubToken)
	second := grants.WorkloadPlaceholder(secrets.GitHubToken)

	if !form.MatchString(first) || !form.MatchString(second) || first == second {
		t.Errorf("the placeholders %q and %q aren't two new texts of the form", first, second)
	}

	if value := grants.WorkloadPlaceholder(secrets.ClaudeCodeOAuthToken); value != "" {
		t.Errorf("a type without a placeholder got %q", value)
	}
}

// checkOnlyServerKey expects the orphan gone, and one key of the deployment left.
func checkOnlyServerKey(t *testing.T, module *afaktserver.Module, orphan, deployment string) {
	t.Helper()

	left := module.Items(t, "")
	if slices.Contains(left, orphan) || len(left) != 1 || !strings.Contains(left[0], deployment) {
		t.Errorf("after the second start: %q", left)
	}
}

// The second start deletes what an interrupted create left, and keeps the server's key,
// which has no record of a secret either.
func TestServerKeyStaysOverARestart(t *testing.T) {
	t.Parallel()

	server := newServer(t)
	module := server.start(t)
	ctx := t.Context()

	err := module.ForIdentity().WriteServerKey(ctx, "authority", secrets.NewBytes([]byte(madeUp)))
	if err != nil {
		t.Fatal(err)
	}

	// An interrupted create leaves the audit entry and the value, and no record.
	var entry audit.Entry

	entry.Action, entry.SecretID = actions.Created(), secrets.NewID(time.Now(), idbytes.New())
	deployment, orphan := module.LeaveOrphan(t, entry.SecretID)

	deps := server.deps(t)
	deps.Audit = &auditLog{[]audit.Entry{entry}}

	again := started(t, deps)
	checkOnlyServerKey(t, again, orphan, deployment)

	key, err := again.ForIdentity().ReadServerKey(ctx, "authority")
	if err != nil || string(key.Reveal()) != madeUp {
		t.Errorf("the server's key after the second start: %v", err)
	}

	if strings.Contains(server.log.String(), "secret value") ||
		strings.Contains(server.log.String(), "recovery incomplete") {
		t.Error("the second start saw the server's key:", server.log)
	}

	names, err := again.ForIdentity().ListServerKeys(ctx)
	if err != nil || !slices.Equal(names, []string{"authority"}) {
		t.Errorf("ListServerKeys() = %q, %v", names, err)
	}

	err = again.ForIdentity().DeleteServerKey(ctx, "authority")
	if err != nil || len(again.Items(t, "")) != 0 {
		t.Errorf("DeleteServerKey() = %v", err)
	}
}

func TestCreateLooksAtTheFormOfAToken(t *testing.T) {
	t.Parallel()

	module := newServer(t).start(t)

	_, err := create(t, module, secrets.GitHubToken, "work", "made-up")

	failure, known := errors.AsType[*secrets.Error](err)
	if !known || failure.Code != secrets.ValueInvalid {
		t.Errorf("got %v", err)
	}
}

// What models needs: the record, the value, and the renewal.
func TestGatewayGrants(t *testing.T) {
	t.Parallel()

	const signIn = "sk-ant-oat01-MADEUPmadeupMADEUPmadeupMADEUPmadeupMADEUP"

	module := newServer(t).start(t)

	created, err := create(t, module, secrets.ClaudeCodeOAuthToken, "claude", signIn)
	if err != nil {
		t.Fatal(err)
	}

	gateway := module.ForGateway()

	record, err := gateway.ReadSecret(t.Context(), created.ID)
	if err != nil || record.Name != "claude" {
		t.Errorf("ReadSecret() = %+v, %v", record, err)
	}

	grant, err := gateway.GrantForProfile(t.Context(), created.ID)
	if err != nil || string(grant.Value()) != signIn {
		t.Fatalf("GrantForProfile(): %v", err)
	}

	// Nothing renews a sign-in of this type.
	err = gateway.Refresh(t.Context(), created.ID, grant.Version)
	if err != nil {
		t.Errorf("Refresh() = %v", err)
	}

	gone := secrets.NewID(record.CreatedAt, [10]byte{})

	_, readErr := gateway.ReadSecret(t.Context(), gone)
	_, grantErr := gateway.GrantForProfile(t.Context(), gone)
	refreshErr := gateway.Refresh(t.Context(), gone, 1)

	for _, err := range []error{readErr, grantErr, refreshErr} {
		if !errors.Is(err, secrets.ErrNotFound) {
			t.Errorf("a secret that nobody created: %v", err)
		}
	}
}

func TestBeforeStart(t *testing.T) {
	t.Parallel()

	module, err := afaktserver.New(newServer(t).deps(t))
	if err != nil || module == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	_, readErr := module.ForGateway().ReadSecret(t.Context(), "id")
	_, grantErr := module.ForGateway().GrantForProfile(t.Context(), "id")
	_, workloadErr := module.ForWorkloads().GrantWorkload(t.Context(), project, nil)
	_, imageErr := module.ForWorkloads().GrantImagePull(t.Context(), project)
	_, keyErr := module.ForIdentity().ReadServerKey(t.Context(), "authority")
	_, listErr := module.ForIdentity().ListServerKeys(t.Context())

	if value := module.ForWorkloads().WorkloadPlaceholder(secrets.GitHubToken); value != "" {
		t.Errorf("a placeholder before the start: %q", value)
	}

	for _, err := range []error{
		readErr, grantErr, workloadErr, imageErr, module.ForGateway().Refresh(t.Context(), "id", 1),
		module.Run(t.Context()), keyErr, listErr,
		module.ForIdentity().WriteServerKey(t.Context(), "authority", secrets.Bytes{}),
		module.ForIdentity().DeleteServerKey(t.Context(), "authority"),
		module.ForWorkloads().CheckWorkloadPlaceholder(t.Context(), project, "work"),
	} {
		if !errors.Is(err, secrets.ErrSecretStoreUnavailable) {
			t.Errorf("before the start: %v", err)
		}
	}
}

// Run stays until its context ends, also for a server that lost its lock.
func TestRun(t *testing.T) {
	t.Parallel()

	for _, lost := range []error{nil, ownership.ErrServerLockLost} {
		server := newServer(t)
		module := server.start(t)
		ctx, stop := context.WithCancel(t.Context())
		done := make(chan error)

		go func() { done <- module.Run(ctx) }()

		server.lock.err = lost

		stop()

		err := <-done
		if err != nil {
			t.Error(err)
		}

		_, err = create(t, module, secrets.GitHubToken, "late", pasted)
		if err == nil {
			t.Error("a stopped module saved a secret")
		}
	}
}

func TestStartRefusesALostLock(t *testing.T) {
	t.Parallel()

	server := newServer(t)
	server.lock.err = ownership.ErrServerLockLost

	module, err := afaktserver.New(server.deps(t))
	if err != nil || module == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	// Recovery lists the values first, and then asks for the lock.
	err = module.Start(t.Context())
	if !errors.Is(err, ownership.ErrServerLockLost) {
		t.Errorf("Start() = %v", err)
	}
}

func TestNewRefuses(t *testing.T) {
	t.Parallel()

	var none afaktserver.Deps

	_, err := afaktserver.New(none)
	if err == nil {
		t.Error("New took no audit log")
	}

	server := newServer(t)
	server.keyFile = filepath.Join(t.TempDir(), "no-key")

	_, err = afaktserver.New(server.deps(t))
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a key file that isn't there: %v", err)
	}

	// Without a key file, the values are in the system's store.
	server.keyFile = ""

	_, err = afaktserver.New(server.deps(t))
	if err != nil {
		t.Errorf("without a key file: %v", err)
	}
}

// A person gives the server an API key as it is, so no provider has anything to do.
func TestEveryOtherTypeHasAProvider(t *testing.T) {
	t.Parallel()

	want := slices.DeleteFunc(secrets.Types(), func(kind secrets.Type) bool {
		return kind.Field() == "apiKey"
	})

	got := newServer(t).start(t).ProvidedTypes()
	if !slices.Equal(got, want) {
		t.Errorf("providers for %q, want %q", got, want)
	}
}
