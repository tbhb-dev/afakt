// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"errors"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/forge"
	"go.tbhb.dev/afakt/internal/modules/forge/internal/domain"
)

// wantField checks that a refusal names the field.
func wantField(t *testing.T, err error, field string) {
	t.Helper()

	if !errors.Is(err, forge.ErrInvalid) || !strings.HasSuffix(err.Error(), ": "+field) {
		t.Errorf("got %v, want the field %q", err, field)
	}
}

func TestNormalizeConnection(t *testing.T) {
	t.Parallel()

	valid := forge.Connection{ID: "", Kind: "forge-2", Address: "https://Forge.test:443/"}

	got, err := domain.NormalizeConnection(valid)
	if err != nil || got != (forge.Connection{ID: "", Kind: "forge-2", Address: forgeAddress}) {
		t.Fatalf("NormalizeConnection() = %+v, %v", got, err)
	}

	for field, change := range map[string]func(*forge.Connection){
		"connection ID": func(c *forge.Connection) { c.ID = "forge_connection_x" },
		"forge kind":    func(c *forge.Connection) { c.Kind = "Forge" },
		"forge address": func(c *forge.Connection) { c.Address = plainAddress },
	} {
		wrong := valid
		change(&wrong)

		_, err = domain.NormalizeConnection(wrong)
		wantField(t, err, field)
	}

	long := valid
	long.Kind = strings.Repeat("k", 64)

	_, err = domain.NormalizeConnection(long)
	wantField(t, err, "forge kind")
}
