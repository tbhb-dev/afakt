// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secretgrants_test

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/secretstest"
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
