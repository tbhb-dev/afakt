// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secretgrants_test

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/secretstest"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/secretgrants"
)

const project = "project_01kc000000e008000000000001"

func TestGitHubToken(t *testing.T) {
	t.Parallel()

	grants := secretstest.NewWorkloadGrants()
	grants.Add(project, "work", "made-up-token")
	tokens := secretgrants.New(grants)

	token, err := tokens.GitHubToken(t.Context(), project, "work")
	if err != nil || token.Reveal() != "made-up-token" {
		t.Errorf("GitHubToken() = %v, %v", token, err)
	}

	grants.Fail(secrets.ErrNotAllowed)

	token, err = tokens.GitHubToken(t.Context(), project, "work")
	if !errors.Is(err, secrets.ErrNotAllowed) || token.Reveal() != "" {
		t.Errorf("after a refusal, GitHubToken() = %v, %v", token, err)
	}
}

// Safety: a secret that can't have a placeholder makes the request invalid, and a store
// that can't answer doesn't read as a yes.
func TestCheckGitHubPlaceholder(t *testing.T) {
	t.Parallel()

	grants := secretstest.NewWorkloadGrants()
	grants.Add(project, "work", "made-up-token")
	tokens := secretgrants.New(grants)

	err := tokens.CheckGitHubPlaceholder(t.Context(), project, "work")
	if err != nil || tokens.GitHubPlaceholder() == "" {
		t.Errorf("a GitHub token: %v", err)
	}

	err = tokens.CheckGitHubPlaceholder(t.Context(), project, "nobody")
	if !errors.Is(err, workloads.ErrInvalidWorkload) {
		t.Errorf("a secret that nobody has: %v", err)
	}

	for failure, want := range map[error]error{
		secrets.ErrNotAllowed:             workloads.ErrInvalidWorkload,
		secrets.ErrInvalidName:            workloads.ErrInvalidWorkload,
		secrets.ErrSecretStoreUnavailable: workloads.ErrCredentialsUnavailable,
	} {
		grants.Fail(failure)

		err = tokens.CheckGitHubPlaceholder(t.Context(), project, "work")
		if !errors.Is(err, want) {
			t.Errorf("after %v: got %v, want %v", failure, err, want)
		}
	}
}
