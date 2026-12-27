// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secret_test

import (
	"errors"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/secret"
)

func TestCheckName(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]error{
		"a":                           nil,
		"a-0":                         nil,
		"a" + strings.Repeat("0", 62): nil,
		"a" + strings.Repeat("0", 63): secret.ErrInvalidName,
		"":                            secret.ErrInvalidName,
		"0a":                          secret.ErrInvalidName,
		"-a":                          secret.ErrInvalidName,
		"Abc":                         secret.ErrInvalidName,
		"a_b":                         secret.ErrInvalidName,
		"a\n":                         secret.ErrInvalidName,
		"é":                           secret.ErrInvalidName,
	} {
		err := secret.CheckName(name)
		if !errors.Is(err, want) {
			t.Errorf("CheckName(%q) = %v, want %v", name, err, want)
		}
	}
}

func TestCheckTransition(t *testing.T) {
	t.Parallel()

	for move, want := range map[[2]secret.State]error{
		{secret.Unchecked, secret.Ready}: nil,
		{secret.Deleted, secret.Deleted}: nil,
		{secret.Deleted, secret.Ready}:   secret.ErrTransition,
		{secret.Missing, secret.Ready}:   secret.ErrTransition,
	} {
		err := secret.CheckTransition(move[0], move[1])
		if !errors.Is(err, want) {
			t.Errorf("transition %q: got %v, want %v", move, err, want)
		}
	}
}

func TestNeedsCheck(t *testing.T) {
	t.Parallel()

	if !secret.GitHubPackagesToken.NeedsCheck() || !secret.CodexLogin.NeedsCheck() ||
		secret.ClaudeCodeOAuthToken.NeedsCheck() {
		t.Error("Codex and GitHub Packages secrets require a check. Claude tokens can skip it.")
	}
}
