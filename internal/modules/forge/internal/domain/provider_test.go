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

func TestNormalizeProvider(t *testing.T) {
	t.Parallel()

	valid := forge.Provider{ID: "", Kind: "forge-2", Address: "https://Forge.test:443/"}

	got, err := domain.NormalizeProvider(valid)
	if err != nil || got != (forge.Provider{ID: "", Kind: "forge-2", Address: forgeAddress}) {
		t.Fatalf("NormalizeProvider() = %+v, %v", got, err)
	}

	for field, change := range map[string]func(*forge.Provider){
		"provider ID":   func(c *forge.Provider) { c.ID = "forge_provider_x" },
		"forge kind":    func(c *forge.Provider) { c.Kind = "Forge" },
		"forge address": func(c *forge.Provider) { c.Address = plainAddress },
	} {
		wrong := valid
		change(&wrong)

		_, err = domain.NormalizeProvider(wrong)
		wantField(t, err, field)
	}

	long := valid
	long.Kind = strings.Repeat("k", 64)

	_, err = domain.NormalizeProvider(long)
	wantField(t, err, "forge kind")
}
