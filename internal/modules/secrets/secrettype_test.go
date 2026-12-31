// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets_test

import (
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/secrets"
)

func TestNeedsCheck(t *testing.T) {
	t.Parallel()

	if !secrets.GitHubPackagesToken.NeedsCheck() || !secrets.CodexLogin.NeedsCheck() ||
		secrets.ClaudeCodeOAuthToken.NeedsCheck() {
		t.Error("Codex and GitHub Packages secrets require a check. Claude tokens can skip it.")
	}
}

// A GitHub token goes only to GitHub, whatever its record or its user says.
func TestHosts(t *testing.T) {
	t.Parallel()

	for _, kind := range secrets.Types() {
		var want []string
		if kind == secrets.GitHubToken {
			want = []string{"api.github.com", "github.com"}
		}

		if hosts := kind.Hosts(); !slices.Equal(hosts, want) {
			t.Errorf("%s: hosts %q, want %q", kind, hosts, want)
		}
	}
}
