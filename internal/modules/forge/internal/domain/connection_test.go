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
	suffix          = "01kc000000e008000000000001"
	fieldConnection = "connection's external ID"
	fieldProvider   = "provider's external ID"
	fieldAccount    = "account"
	fieldAddress    = "address"
)

func TestNormalizeConnection(t *testing.T) {
	t.Parallel()

	valid := forge.Connection{
		ID: "", ProviderID: suffix, ExternalID: "0a", Account: "Owner",
		State: forge.ConnectionActive,
	}
	want := valid
	want.ProviderID = "forge_provider_" + suffix

	for _, state := range []forge.ConnectionState{
		forge.ConnectionActive, forge.ConnectionRemoved,
	} {
		valid.State, want.State = state, state

		got, err := domain.NormalizeConnection(valid)
		if err != nil || got != want {
			t.Errorf("NormalizeConnection() = %+v, %v, want %+v", got, err, want)
		}
	}

	unknown := valid
	unknown.ProviderID = "forge_connection_" + suffix

	_, err := domain.NormalizeConnection(unknown)
	if !errors.Is(err, forge.ErrProviderUnknown) {
		t.Errorf("got %v, want %v", err, forge.ErrProviderUnknown)
	}

	type change = func(i *forge.Connection, value string)

	identifier := func(i *forge.Connection, v string) { i.ID = v }
	external := func(i *forge.Connection, v string) { i.ExternalID = v }
	account := func(i *forge.Connection, v string) { i.Account = v }
	state := func(i *forge.Connection, v string) { i.State = forge.ConnectionState(v) }

	for _, wrong := range []struct {
		field, value string
		set          change
	}{
		{"connection ID", "forge_connection_x", identifier},
		{fieldConnection, "", external},
		{fieldConnection, "01", external},
		{fieldConnection, "a/b", external},
		{fieldConnection, "a\tb", external},
		{fieldConnection, "é", external},
		{fieldConnection, strings.Repeat("1", 65), external},
		{fieldAccount, "", account},
		{fieldAccount, strings.Repeat("n", 256), account},
		{fieldAccount, "a\x7fb", account},
		{fieldAccount, "a\xffb", account},
		{"state", "", state},
		{"state", "suspended", state},
	} {
		connection := valid
		wrong.set(&connection, wrong.value)

		_, err = domain.NormalizeConnection(connection)
		wantField(t, err, wrong.field)
	}
}

func TestCheckConnection(t *testing.T) {
	t.Parallel()

	var connection forge.Connection

	connection.State = forge.ConnectionActive

	err := domain.CheckConnection(connection)
	if err != nil {
		t.Errorf("an active connection: %v", err)
	}

	connection.State = forge.ConnectionRemoved

	err = domain.CheckConnection(connection)
	if !errors.Is(err, forge.ErrConnectionRemoved) {
		t.Errorf("a removed connection: %v", err)
	}
}
