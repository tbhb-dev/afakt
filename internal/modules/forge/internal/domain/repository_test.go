// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/forge"
	"go.tbhb.dev/afakt/internal/modules/forge/internal/domain"
)

func TestNormalizeRepository(t *testing.T) {
	t.Parallel()

	valid := forge.NewRepository{
		ForgeAddress: "https://Forge.test:443/", ConnectionExternalID: "0a",
		ExternalID: "1296269", Name: "repo", Address: "https://FORGE.test/Owner/repo",
	}

	got, err := domain.NormalizeRepository(valid)
	if err != nil || got.ForgeAddress != forgeAddress ||
		got.Address != "https://forge.test/Owner/repo" {
		t.Fatalf("NormalizeRepository() = %+v, %v", got, err)
	}

	type change = func(n *forge.NewRepository, value string)

	forgeAddressOf := func(n *forge.NewRepository, v string) { n.ForgeAddress = v }
	connection := func(n *forge.NewRepository, v string) { n.ConnectionExternalID = v }
	external := func(n *forge.NewRepository, v string) { n.ExternalID = v }
	name := func(n *forge.NewRepository, v string) { n.Name = v }
	address := func(n *forge.NewRepository, v string) { n.Address = v }

	for _, wrong := range []struct {
		field, value string
		set          change
	}{
		{"forge address", plainAddress, forgeAddressOf},
		{fieldConnection, "", connection},
		{"external ID", "01296269", external},
		{"name", "", name},
		{fieldAddress, "https://other.test/owner/repo", address},
		{fieldAddress, "https://forge.test/", address},
		{fieldAddress, "forge.test/owner/repo", address},
		{fieldAddress, "https://forge.test/é", address},
		{fieldAddress, "https://forge.test/" + strings.Repeat("r", 2030), address},
	} {
		repository := valid
		wrong.set(&repository, wrong.value)

		_, err = domain.NormalizeRepository(repository)
		wantField(t, err, wrong.field)
	}
}
