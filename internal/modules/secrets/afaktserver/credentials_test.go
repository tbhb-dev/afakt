// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver_test

import (
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	workloadhttp "go.tbhb.dev/afakt/internal/httpapi/workload"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	workloadsserver "go.tbhb.dev/afakt/internal/modules/workloads/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/sdk/go/workload"
)

// One test over HTTP follows a stored GitHub token to the supervisor of a workload,
// through the modules of secrets and workloads on one SQLite database.

const (
	otherProject = "project_01kc000000e008000000000002"
	firstWorker  = "worker_01kc000000e008000000000004"
	secondWorker = "worker_01kc000000e008000000000005"
	version      = "test"

	stored          = "stored-token"
	deleted         = "deleted-token"
	foreign         = "foreign-token"
	forgeCredential = "forge"
)

// bothModules is the two modules on one database, and the workload API over HTTP.
type bothModules struct {
	database  *database.DB
	secrets   *afaktserver.Module
	workloads *workloadsserver.Module
	client    *workload.ClientWithResponses
	server    server
}

// serve serves the handler over HTTP, and returns the generated client of it.
func serve(t *testing.T, handler *workloadhttp.Handler) *workload.ClientWithResponses {
	t.Helper()

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	served := httptest.NewServer(mux)
	t.Cleanup(served.Close)

	client, err := workload.NewClientWithResponses(served.URL)
	noError(t, err)

	return client
}

func newBothModules(t *testing.T) bothModules {
	t.Helper()

	var none bothModules

	kept := newServer(t)
	logger := slog.New(slog.NewTextHandler(kept.log, nil))
	opened := kept.open(t, afaktserver.Migrations(), workloadsserver.Migrations())

	deps := kept.depsOn(opened)
	deps.Log = logger
	secretsModule := startModule(t, deps)

	workloadsModule, err := workloadsserver.New(workloadsserver.Deps{
		DB: opened.For("workloads"), DeploymentID: opened.DeploymentID,
		Secrets: secretsModule.ForWorkloads(), Version: version, Project: project, Log: logger,
		// No credential reads or writes content.
		Content: struct{ workloadsserver.ContentStore }{ContentStore: nil},
	})
	if err != nil || workloadsModule == nil {
		t.Fatal(err)

		return none // For the nil analyzer.
	}

	handler, err := workloadhttp.New(workloadhttp.Deps{
		Claims: workloadsModule.Claims(), Log: logger,
	})
	if err != nil || handler == nil {
		t.Fatal(err)

		return none // For the nil analyzer.
	}

	return bothModules{opened, secretsModule, workloadsModule, serve(t, handler), kept}
}

// createSecret saves a secret of type github-token in a project.
func (both bothModules) createSecret(t *testing.T, projectID, name string) {
	t.Helper()

	var request secrets.NewSecret

	request.Record.ProjectID, request.Record.Name = projectID, name
	request.Record.Type = secrets.GitHubToken
	request.Data = secrets.TextData(secrets.GitHubToken.Field(), pasted)
	request.Actor = "uid:1000"

	_, err := both.secrets.Creator().Create(t.Context(), request)
	noError(t, err)
}

// deleteSecret marks the record as the module's store does for a deletion. Nothing of the
// server deletes a secret yet.
func (both bothModules) deleteSecret(t *testing.T, name string) {
	t.Helper()

	querier, err := both.database.For("secrets").Querier(t.Context())
	if err != nil || querier == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	result, err := querier.ExecContext(t.Context(),
		"UPDATE secrets SET state='deleted', revision=revision+1 WHERE name=$1", name)
	if err != nil || result == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	rows, err := result.RowsAffected()
	if err != nil || rows != 1 {
		t.Fatalf("deleted %d secrets: %v", rows, err)
	}
}

func report(workerID, name string, run int64) workloads.Report {
	var message workloads.Report

	message.ID, message.Name, message.Version = workerID, name, version
	message.OS, message.Architecture, message.Run, message.Sequence = "linux", "amd64", run, 1
	message.Complete = true
	message.Allocatable = workloads.WorkerResources{CPUs: 16, MemoryBytes: 64 << 30, Workloads: 8}

	return message
}

// register saves a worker's report, and doesn't wait for more.
func (both bothModules) register(t *testing.T, message workloads.Report) {
	t.Helper()

	_, err := both.workloads.Reports().Report(t.Context(), message)
	noError(t, err)
}

// claimed creates a workload that names these secrets, and claims its start for the
// worker of message.
func (both bothModules) claimed(
	t *testing.T, message workloads.Report, name string, secretNames ...string,
) (workloads.CreatedWorkload, workloads.Claim) {
	t.Helper()

	credentials := make([]workloads.CredentialReference, 0, len(secretNames))

	for _, secretName := range secretNames {
		credentials = append(credentials, workloads.CredentialReference{
			Name: forgeCredential,
			GitHubPersonalAccessToken: workloads.GitHubPersonalAccessToken{
				SecretName: secretName,
			},
			Placeholder: nil,
		})
	}

	return both.claimWith(t, message, name, credentials)
}

func (both bothModules) claimWith(
	t *testing.T,
	message workloads.Report,
	name string,
	credentials []workloads.CredentialReference,
) (workloads.CreatedWorkload, workloads.Claim) {
	t.Helper()

	var none workloads.Claim

	created, err := both.workloads.Reports().CreateWorkload(t.Context(),
		workloads.CreateWorkloadRequest{
			ProjectID: project, Name: name, RequestKey: name, TTL: time.Hour,
			Spec: workloads.JobSpec{
				Type: "job", Resources: workloads.JobResources{VCPUs: 1, Memory: "1GiB"},
				Containers: []workloads.JobContainer{{
					Name: "main", Image: "example.test/tools@sha256:" + strings.Repeat("a", 64),
					Command: []string{"claude"},
				}},
				LLMProfile: "claude-code:primary", Credentials: credentials,
			},
		})
	noError(t, err)

	answer, err := both.workloads.Reports().Answer(t.Context(), message)
	noError(t, err)

	for _, offer := range answer.Reserved {
		if offer.StartID != created.StartID {
			continue
		}

		claim := workloads.Claim{
			StartID: offer.StartID, WorkerID: message.ID,
			Run: message.Run, Reservation: offer.Reservation,
		}

		_, err = both.workloads.Claims().Claim(t.Context(), claim)
		noError(t, err)

		return created, claim
	}

	t.Fatalf("no reservation of %s in %+v", created.StartID, answer.Reserved)

	return created, none
}

func (both bothModules) ask(
	t *testing.T, claim workloads.Claim,
) *workload.GetStartCredentialsResponse {
	t.Helper()

	answer, err := both.client.GetStartCredentialsWithResponse(t.Context(), claim.StartID,
		&workload.GetStartCredentialsParams{
			Id: claim.WorkerID, Run: int(claim.Run), Reservation: int(claim.Reservation),
		})
	if err != nil || answer == nil {
		t.Fatal(err)

		return new(workload.GetStartCredentialsResponse) // For the nil analyzer.
	}

	return answer
}

// readToken expects the one token of the claim's workload.
func (both bothModules) readToken(t *testing.T, claim workloads.Claim) {
	t.Helper()

	answer := both.ask(t, claim)
	if answer.JSON200 == nil || len(answer.JSON200.Credentials) != 1 {
		t.Fatalf("got the answer %v", answer)

		return // For the nil analyzer.
	}

	credential := answer.JSON200.Credentials[0]
	if credential.Name != forgeCredential || string(credential.Token) != pasted ||
		credential.Kind != workloads.GitHubTokenKind ||
		answer.HTTPResponse.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("got %v, with Cache-Control %q",
			credential, answer.HTTPResponse.Header.Get("Cache-Control"))
	}
}

// refused expects a refusal that doesn't tell of the secret, and returns its detail.
func (both bothModules) refused(
	t *testing.T, claim workloads.Claim, status int, code string,
) string {
	t.Helper()

	answer := both.ask(t, claim)

	var refusal struct{ Code, Detail string }

	err := json.Unmarshal(answer.Body, &refusal, json.MatchCaseInsensitiveNames(true))
	if err != nil || answer.StatusCode() != status || refusal.Code != code {
		t.Errorf("got %d %s, want %d %s", answer.StatusCode(), answer.Body, status, code)
	}

	for _, secret := range []string{pasted, deleted, foreign} {
		if strings.Contains(string(answer.Body), secret) {
			t.Errorf("the refusal %s tells of %s", answer.Body, secret)
		}
	}

	return refusal.Detail
}

func noError(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func TestSupervisorGetsTheStoredToken(t *testing.T) {
	t.Parallel()

	both := newBothModules(t)
	both.createSecret(t, project, stored)

	mine := report(firstWorker, "studio", 1)
	both.register(t, mine)

	created, claim := both.claimed(t, mine, "with-token", stored)
	both.readToken(t, claim)

	// A worker holds one start at a time, so the next workload goes to a second one.
	second := report(secondWorker, "laptop", 1)
	both.register(t, second)

	_, none := both.claimed(t, second, "without-credentials")

	answer := both.ask(t, none)

	if answer.JSON200 == nil || answer.JSON200.Credentials == nil ||
		len(answer.JSON200.Credentials) != 0 {
		t.Errorf("a workload without credentials got %v", answer)
	}

	// Another worker knows the start and the reservation.
	other := claim
	other.WorkerID = secondWorker
	both.refused(t, other, http.StatusConflict, "CredentialsNotAccepted")

	missing := claim
	missing.StartID = "workload_start_01kc000000e008000000000009"
	both.refused(t, missing, http.StatusNotFound, "NotFound")

	// The start ends.
	exitCode := 0
	noError(t, both.workloads.Claims().ConfirmEnd(t.Context(), workloads.EndReport{
		Claim: claim, CreationMarker: true,
		Result: workloads.Result{
			ExitCode: &exitCode, Reason: "",
			StartedAt: time.Now(), FinishedAt: time.Now(),
			Stdout: workloads.ResultStream{Size: 0, Missing: false},
			Stderr: workloads.ResultStream{Size: 0, Missing: false},
		},
	}))
	both.refused(t, claim, http.StatusConflict, "CredentialsNotAccepted")

	log := both.server.log.String()
	if strings.Contains(log, pasted) || !strings.Contains(log, created.StartID) {
		t.Error("the log has the token, or lacks the refused start")
	}
}

// Safety: the value intended for the guest is separate from the granted token.
// Liveness: each claimed start receives a fresh placeholder with its credentials.
func TestClaimedStartsGetFreshPlaceholders(t *testing.T) {
	t.Parallel()

	both := newBothModules(t)
	both.createSecret(t, project, stored)

	names := []string{"GH_TOKEN", "GITHUB_TOKEN"}
	refs := []workloads.CredentialReference{
		{
			Name:                      forgeCredential,
			GitHubPersonalAccessToken: workloads.GitHubPersonalAccessToken{SecretName: stored},
			Placeholder: &workloads.CredentialPlaceholder{
				EnvNames: names,
				Generate: true,
			},
		},
	}

	get := func(workerID, name string) string {
		t.Helper()

		worker := report(workerID, name, 1)
		both.register(t, worker)

		_, claim := both.claimWith(t, worker, name, refs)
		answer := both.ask(t, claim)

		if answer.JSON200 == nil || len(answer.JSON200.Credentials) != 1 {
			t.Fatal("the claimed start did not receive the credential")

			return ""
		}

		credential := answer.JSON200.Credentials[0]
		placeholder := credential.Placeholder

		if string(credential.Token) != pasted || placeholder == nil ||
			!slices.Equal(placeholder.EnvNames, names) ||
			!strings.HasPrefix(placeholder.Value, "ghp_afakt_test") ||
			strings.Contains(placeholder.Value, pasted) {
			t.Fatal("the answer did not carry a generated substitute and the separate token")

			return ""
		}

		return placeholder.Value
	}

	first, second := get(firstWorker, "first"), get(secondWorker, "second")
	if first == second {
		t.Fatal("two starts received the same placeholder")
	}
}

func TestNamedSecretWithoutPlaceholderProvider(t *testing.T) {
	t.Parallel()

	both := newBothModules(t)
	kind := secrets.ClaudeCodeOAuthToken
	_, err := both.secrets.CreateSecret(
		t.Context(),
		project,
		"other",
		kind,
		secrets.TextData(
			kind.Field(),
			"sk-ant-oat01-"+strings.Repeat("MADEUP", 8),
		),
		"uid:1000",
		true,
	)
	noError(t, err)

	err = both.secrets.ForWorkloads().CheckWorkloadPlaceholder(t.Context(), project, "other")
	if !errors.Is(err, secrets.ErrNotAllowed) {
		t.Errorf("a different secret type got a placeholder: %v", err)
	}
}

func TestRunOfTheWorkerThatEnded(t *testing.T) {
	t.Parallel()

	both := newBothModules(t)
	both.createSecret(t, project, stored)

	mine := report(firstWorker, "studio", 1)
	both.register(t, mine)

	_, claim := both.claimed(t, mine, "with-token", stored)
	both.readToken(t, claim)

	both.register(t, report(firstWorker, "studio", 2))
	both.refused(t, claim, http.StatusConflict, "CredentialsNotAccepted")

	// The new run didn't make the claim.
	claim.Run = 2
	both.refused(t, claim, http.StatusConflict, "CredentialsNotAccepted")
}

func TestSecretsThatTheWorkloadCantHave(t *testing.T) {
	t.Parallel()

	both := newBothModules(t)
	both.createSecret(t, project, deleted)
	both.createSecret(t, otherProject, foreign)

	mine := report(firstWorker, "studio", 1)
	both.register(t, mine)

	_, gone := both.claimed(t, mine, "names-a-deleted-secret", deleted)
	both.readToken(t, gone)
	both.deleteSecret(t, deleted)

	second := report(secondWorker, "laptop", 1)
	both.register(t, second)

	_, elsewhere := both.claimed(t, second, "names-a-foreign-secret", foreign)

	first := both.refused(t, gone, http.StatusServiceUnavailable, "CredentialsUnavailable")
	again := both.refused(t, elsewhere, http.StatusServiceUnavailable, "CredentialsUnavailable")

	if first != again {
		t.Errorf("the answers %q and %q tell the reasons apart", first, again)
	}

	if strings.Contains(both.server.log.String(), pasted) {
		t.Error("the log has the token")
	}
}
