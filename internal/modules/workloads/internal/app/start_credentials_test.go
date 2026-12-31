// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
)

const credentialSpec = `{"credentials":[{"name":"forge","githubPersonalAccessToken":{"secretName":"saved-token"}}]}`

type credentialRecords struct{ *memory }

func (r credentialRecords) ReadCredentials(
	_ context.Context,
	claim workloads.Claim,
) (app.CredentialRow, error) {
	start, found := r.starts[claim.StartID]
	if !found {
		return app.CredentialRow{}, workloads.ErrWorkloadNotFound
	}

	return app.CredentialRow{
		Start: start, Worker: r.worker(claim.WorkerID), Spec: r.workloads[start.WorkloadID].Spec,
	}, nil
}

type tokenReader func(context.Context, string, string) (workloads.CredentialToken, error)

func (reader tokenReader) GitHubToken(
	ctx context.Context, project, name string,
) (workloads.CredentialToken, error) {
	return reader(ctx, project, name)
}

func (tokenReader) CheckGitHubPlaceholder(context.Context, string, string) error { return nil }

func (tokenReader) GitHubPlaceholder() string { return "ghp_fixture" }

func TestStartCredentials(t *testing.T) {
	t.Parallel()

	var reads int

	ctx, store := t.Context(), oneStart()
	setCredentialSpec(store, credentialSpec)

	gotToken := workloads.NewCredentialToken("fixture token")

	service := credentialClaims(
		store,
		func(_ context.Context, project, name string) (workloads.CredentialToken, error) {
			reads++

			if project != projectID || name != "saved-token" {
				t.Fatalf("looked up %q in %q", name, project)
			}

			return gotToken, nil
		},
	)

	expectCredentialRefusal(t, service, holder())

	_, err := service.Claim(ctx, holder())
	if err != nil {
		t.Fatal(err)
	}

	expectForgeCredential(t, service, gotToken)

	for _, claim := range []workloads.Claim{
		{StartID: "s", WorkerID: "x", Run: 2, Reservation: 1},
		{StartID: "s", WorkerID: "w", Run: 2, Reservation: 2},
		{StartID: "s", WorkerID: "w", Run: 1, Reservation: 1},
	} {
		expectCredentialRefusal(t, service, claim)
	}

	restarted := holder()
	restarted.Run++
	row := store.rows["w"]
	row.Run = restarted.Run
	store.rows["w"] = row

	expectCredentialRefusal(t, service, restarted)
	expectCredentialRefusal(t, service, holder())

	if reads != 1 {
		t.Fatalf("the secrets port was called %d times", reads)
	}
}

// placeholderTokens is a tokenReader whose answers about placeholders a test sets.
type placeholderTokens struct {
	tokenReader

	check error
	value string
}

func (p placeholderTokens) CheckGitHubPlaceholder(context.Context, string, string) error {
	return p.check
}

func (p placeholderTokens) GitHubPlaceholder() string { return p.value }

func readFixtureToken(context.Context, string, string) (workloads.CredentialToken, error) {
	return workloads.NewCredentialToken("fixture token"), nil
}

// Liveness: a claimed start gets the placeholder that its spec asks for.
// Safety: without a text for it, the start gets no credentials.
func TestStartCredentialsPlaceholder(t *testing.T) {
	t.Parallel()

	store, claim := oneStart(), holder()
	setCredentialSpec(store, `{"credentials":[{"name":"forge",`+
		`"githubPersonalAccessToken":{"secretName":"saved-token"},`+
		`"placeholder":{"envNames":["GH_TOKEN"],"generate":true}}]}`)

	_, err := claims(store).Claim(t.Context(), claim)
	if err != nil {
		t.Fatal(err)
	}

	ask := func(value string) ([]workloads.Credential, error) {
		return app.NewClaims(app.Deps{
			Store:            credentialRecords{store},
			CredentialTokens: placeholderTokens{readFixtureToken, nil, value},
		}).Credentials(t.Context(), claim)
	}

	list, err := ask("ghp_fixture")
	if err != nil || len(list) != 1 || list[0].Placeholder == nil ||
		list[0].Placeholder.Value != "ghp_fixture" ||
		list[0].Placeholder.EnvNames[0] != "GH_TOKEN" {
		t.Errorf("got %v, %v", list, err)
	}

	list, err = ask("")
	if list != nil || !errors.Is(err, workloads.ErrCredentialsUnavailable) {
		t.Errorf("no placeholder text: %v, %v", list, err)
	}
}

// Safety: a placeholder that no provider can make is refused before anything is saved.
func TestCreateChecksThePlaceholderProvider(t *testing.T) {
	t.Parallel()

	request := workloads.CreateWorkloadRequest{
		ProjectID: projectID, Name: "job", RequestKey: "key", TTL: time.Hour,
		Spec: workloads.JobSpec{
			Type:      "job",
			Resources: workloads.JobResources{VCPUs: 1, Memory: "1GiB"},
			Containers: []workloads.JobContainer{{
				Name: "main", Image: "tools@sha256:" + strings.Repeat("a", 64), Command: nil,
			}},
			LLMProfile: "",
			Credentials: []workloads.CredentialReference{{
				Name: "forge",
				GitHubPersonalAccessToken: workloads.GitHubPersonalAccessToken{
					SecretName: "saved-token",
				},
				Placeholder: &workloads.CredentialPlaceholder{
					EnvNames: []string{"GH_TOKEN"}, Generate: true,
				},
			}},
		},
	}

	for name, test := range map[string]struct {
		tokens app.CredentialTokens
		want   error
	}{
		"no secrets": {nil, workloads.ErrCredentialsUnavailable},
		"wrong type": {
			placeholderTokens{nil, workloads.ErrInvalidWorkload, ""},
			workloads.ErrInvalidWorkload,
		},
		"no answer": {placeholderTokens{nil, errTokenProvider, ""}, errTokenProvider},
	} {
		store := oneStart()
		saved := len(store.workloads)
		deps := app.Deps{Store: store, CredentialTokens: test.tokens}
		reports := app.NewReportService(deps, "test")

		_, err := reports.CreateWorkload(t.Context(), request)
		if !errors.Is(err, test.want) || len(store.workloads) != saved {
			t.Errorf("%s: got %v, want %v", name, err, test.want)
		}
	}
}

func expectForgeCredential(t *testing.T, service app.Claims, token workloads.CredentialToken) {
	t.Helper()

	credentials, err := service.Credentials(t.Context(), holder())
	if err != nil || len(credentials) != 1 || credentials[0].Name != "forge" ||
		credentials[0].Kind != workloads.GitHubTokenKind || credentials[0].Token.Reveal() != token.Reveal() {
		t.Fatalf("got %v, %v", credentials, err)
	}
}

var errTokenProvider = errors.New("provider error includes a private token")

func TestCredentialErrors(t *testing.T) {
	t.Parallel()

	store := oneStart()
	claim := holder()
	ctx := t.Context()

	_, err := claims(store).Claim(ctx, claim)
	if err != nil {
		t.Fatal(err)
	}

	service := credentialClaims(store, nil)

	list, err := service.Credentials(ctx, claim)
	if err != nil || list == nil || len(list) != 0 {
		t.Fatalf("empty spec: got %#v, %v", list, err)
	}

	missing := claim
	missing.StartID = "no-such-start"

	_, err = service.Credentials(ctx, missing)
	if !errors.Is(err, workloads.ErrWorkloadNotFound) {
		t.Errorf("missing start: %v", err)
	}

	for _, spec := range []workloads.StoredSpec{`{"credentials":"wrong shape"}`, credentialSpec} {
		setCredentialSpec(store, spec)

		_, err = service.Credentials(ctx, claim)
		if !errors.Is(err, workloads.ErrCredentialsUnavailable) {
			t.Errorf("unavailable references: %v", err)
		}
	}

	expectProviderErrorMasked(t, store, claim)
}

func expectProviderErrorMasked(t *testing.T, store *memory, claim workloads.Claim) {
	t.Helper()

	service := credentialClaims(
		store,
		func(context.Context, string, string) (workloads.CredentialToken, error) {
			return workloads.CredentialToken{}, errTokenProvider
		},
	)

	list, err := service.Credentials(t.Context(), claim)
	if list != nil || !errors.Is(err, workloads.ErrCredentialsUnavailable) ||
		strings.Contains(err.Error(), errTokenProvider.Error()) {
		t.Errorf("provider failure: %v, %v", list, err)
	}
}

func TestCredentialStop(t *testing.T) {
	t.Parallel()

	store := oneStart()
	ctx, claim := t.Context(), holder()

	setCredentialSpec(store, credentialSpec)

	_, err := claims(store).Claim(ctx, claim)
	if err != nil {
		t.Fatal(err)
	}

	service := credentialClaims(
		store,
		func(ctx context.Context, _, _ string) (workloads.CredentialToken, error) {
			err := reportService(store).StopStart(ctx, projectID, "a", "s", time.Second)
			if err != nil {
				t.Fatal(err)
			}

			return workloads.NewCredentialToken("fixture token"), nil
		},
	)

	// A stop between reading the reference and returning the token wins.
	expectCredentialRefusal(t, service, claim)
	expectCredentialRefusal(t, service, claim)
}

func credentialClaims(store *memory, reader tokenReader) app.Claims {
	var deps app.Deps

	deps.Store = credentialRecords{store}

	if reader != nil {
		deps.CredentialTokens = reader
	}

	return app.NewClaims(deps)
}

func expectCredentialRefusal(t *testing.T, service app.Claims, claim workloads.Claim) {
	t.Helper()

	credentials, err := service.Credentials(t.Context(), claim)
	if credentials != nil || !errors.Is(err, workloads.ErrClaimRefused) {
		t.Fatalf("unexpected credentials answer: %v, %v", credentials, err)
	}
}

func setCredentialSpec(store *memory, spec workloads.StoredSpec) {
	record := store.workloads["a"]
	record.Spec = spec
	store.workloads["a"] = record
}
