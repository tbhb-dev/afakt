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

func TestProjectID(t *testing.T) {
	t.Parallel()

	for _, spelled := range []string{suffix, "project_" + suffix} {
		got, err := domain.ProjectID(spelled)
		if err != nil || got != "project_"+suffix {
			t.Errorf("ProjectID(%q) = %q, %v", spelled, got, err)
		}
	}

	_, err := domain.ProjectID("project_missing")
	if !errors.Is(err, forge.ErrProjectNotFound) {
		t.Errorf("got %v, want %v", err, forge.ErrProjectNotFound)
	}
}

func TestNormalizeRepository(t *testing.T) {
	t.Parallel()

	valid := forge.NewRepository{
		ForgeAddress: "https://Forge.test:443/", InstallationExternalID: "0a",
		ExternalID: "1296269", Name: "repo", Address: "https://FORGE.test/Owner/repo",
	}

	got, err := domain.NormalizeRepository(valid)
	if err != nil || got.ForgeAddress != forgeAddress ||
		got.Address != "https://forge.test/Owner/repo" {
		t.Fatalf("NormalizeRepository() = %+v, %v", got, err)
	}

	type change = func(n *forge.NewRepository, value string)

	forgeAddressOf := func(n *forge.NewRepository, v string) { n.ForgeAddress = v }
	installation := func(n *forge.NewRepository, v string) { n.InstallationExternalID = v }
	external := func(n *forge.NewRepository, v string) { n.ExternalID = v }
	name := func(n *forge.NewRepository, v string) { n.Name = v }
	address := func(n *forge.NewRepository, v string) { n.Address = v }

	for _, wrong := range []struct {
		field, value string
		set          change
	}{
		{"forge address", plainAddress, forgeAddressOf},
		{fieldInstallation, "", installation},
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
