// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"errors"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/domain"
)

func TestCheckName(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]error{
		"a":                           nil,
		"a-0":                         nil,
		"a" + strings.Repeat("0", 62): nil,
		"a" + strings.Repeat("0", 63): secrets.ErrInvalidName,
		"":                            secrets.ErrInvalidName,
		"0a":                          secrets.ErrInvalidName,
		"-a":                          secrets.ErrInvalidName,
		"Abc":                         secrets.ErrInvalidName,
		"a_b":                         secrets.ErrInvalidName,
		"a\n":                         secrets.ErrInvalidName,
		"é":                           secrets.ErrInvalidName,
	} {
		err := domain.CheckName(name)
		if !errors.Is(err, want) {
			t.Errorf("CheckName(%q) = %v, want %v", name, err, want)
		}
	}
}

func TestCheckTransition(t *testing.T) {
	t.Parallel()

	for move, want := range map[[2]secrets.State]error{
		{secrets.Unchecked, secrets.Ready}: nil,
		{secrets.Deleted, secrets.Deleted}: nil,
		{secrets.Deleted, secrets.Ready}:   secrets.ErrTransition,
		{secrets.Missing, secrets.Ready}:   secrets.ErrTransition,
	} {
		err := domain.CheckTransition(move[0], move[1])
		if !errors.Is(err, want) {
			t.Errorf("transition %q: got %v, want %v", move, err, want)
		}
	}
}

func TestKey(t *testing.T) {
	t.Parallel()

	got := domain.Key("deployment", "secret", 10)
	if want := "afakt/deployment/secret/10"; got != want {
		t.Errorf("Key() = %q, want %q", got, want)
	}
}
