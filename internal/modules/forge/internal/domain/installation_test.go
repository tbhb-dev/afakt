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

// suffix is an ID without its prefix, and the rest are fields that refusals name.
const (
	suffix            = "01kc000000e008000000000001"
	fieldInstallation = "installation's external ID"
	fieldAccount      = "account"
	fieldAddress      = "address"
)

func TestNormalizeInstallation(t *testing.T) {
	t.Parallel()

	valid := forge.Installation{
		ID: "", ConnectionID: suffix, ExternalID: "0a", Account: "Owner",
		State: forge.InstallationActive,
	}
	want := valid
	want.ConnectionID = "forge_connection_" + suffix

	for _, state := range []forge.InstallationState{
		forge.InstallationActive, forge.InstallationRemoved,
	} {
		valid.State, want.State = state, state

		got, err := domain.NormalizeInstallation(valid)
		if err != nil || got != want {
			t.Errorf("NormalizeInstallation() = %+v, %v, want %+v", got, err, want)
		}
	}

	unknown := valid
	unknown.ConnectionID = "forge_installation_" + suffix

	_, err := domain.NormalizeInstallation(unknown)
	if !errors.Is(err, forge.ErrConnectionUnknown) {
		t.Errorf("got %v, want %v", err, forge.ErrConnectionUnknown)
	}

	type change = func(i *forge.Installation, value string)

	identifier := func(i *forge.Installation, v string) { i.ID = v }
	external := func(i *forge.Installation, v string) { i.ExternalID = v }
	account := func(i *forge.Installation, v string) { i.Account = v }
	state := func(i *forge.Installation, v string) { i.State = forge.InstallationState(v) }

	for _, wrong := range []struct {
		field, value string
		set          change
	}{
		{"installation ID", "forge_installation_x", identifier},
		{fieldInstallation, "", external},
		{fieldInstallation, "01", external},
		{fieldInstallation, "a/b", external},
		{fieldInstallation, "a\tb", external},
		{fieldInstallation, "é", external},
		{fieldInstallation, strings.Repeat("1", 65), external},
		{fieldAccount, "", account},
		{fieldAccount, strings.Repeat("n", 256), account},
		{fieldAccount, "a\x7fb", account},
		{fieldAccount, "a\xffb", account},
		{"state", "", state},
		{"state", "suspended", state},
	} {
		installation := valid
		wrong.set(&installation, wrong.value)

		_, err = domain.NormalizeInstallation(installation)
		wantField(t, err, wrong.field)
	}
}

func TestCheckInstallation(t *testing.T) {
	t.Parallel()

	var installation forge.Installation

	installation.State = forge.InstallationActive

	err := domain.CheckInstallation(installation)
	if err != nil {
		t.Errorf("an active installation: %v", err)
	}

	installation.State = forge.InstallationRemoved

	err = domain.CheckInstallation(installation)
	if !errors.Is(err, forge.ErrInstallationRemoved) {
		t.Errorf("a removed installation: %v", err)
	}
}
