// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets_test

import (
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
