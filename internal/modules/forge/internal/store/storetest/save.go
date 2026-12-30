// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"maps"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/forge"
	"go.tbhb.dev/afakt/internal/platform/history"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// wantRevision checks one revision of a record.
func (s server) wantRevision(
	test reporter, kind history.Kind, recordID string, number int, want stored,
) {
	test.Helper()

	got := s.revision(test, kind, recordID, number)
	if got.Project != want.Project || got.Actor != want.Actor ||
		!maps.Equal(got.Fields, want.Fields) {
		test.Errorf("revision %d of %s: %+v, want %+v", number, recordID, got, want)
	}
}

// The name that a save gives an account, and the field of the history for it.
const renamed, fieldAccount, fieldState = "renamed", "accountName", "state"

// byServer is a revision that the server writes, of a record without a project.
func byServer(fields map[string]string) stored {
	return stored{Project: "", Actor: string(history.Server), Fields: fields}
}

func checkConnection(t *testing.T, env world) {
	t.Helper()

	save := func(kind, address string) (forge.Connection, error) {
		return env.first.connections.Save(t.Context(),
			forge.Connection{ID: "", Kind: kind, Address: address})
	}

	saved, err := save(forgeKind, "HTTPS://Forge.Test:443/")
	must(t, err)

	if saved.Kind != forgeKind || saved.Address != forgeAddress {
		t.Errorf("saved %+v", saved)
	}

	env.first.wantRows(t, "1 0 0 0 1 1")
	env.first.wantRevision(t, forge.ConnectionKind, saved.ID, 1,
		byServer(map[string]string{"kind": forgeKind, "address": forgeAddress}))
	env.first.wantEvents(t, "", forge.ConnectionKind, saved.ID, "1")

	again, err := save(forgeKind, forgeAddress)
	must(t, err)

	if again != saved {
		t.Errorf("saved again %+v, want %+v", again, saved)
	}

	_, err = save("other", forgeAddress)
	wantError(t, err, forge.ErrInvalid)

	_, err = save(forgeKind, "http://forge.test")
	wantError(t, err, forge.ErrInvalid)

	env.first.wantRows(t, "1 0 0 0 1 1")
}

// times reads when an installation's record was made and last changed, and its
// revision.
func (s server) times(test reporter) string {
	test.Helper()

	return s.text(test, `SELECT revision || ' ' || created_at || ' ' || updated_at
		FROM forge_installations`)
}

func checkInstallation(t *testing.T, env world) {
	t.Helper()

	connection, saved := env.first.installed(t, forgeAddress, "1", forge.InstallationActive)
	env.first.wantRows(t, "1 1 0 0 2 2")
	env.first.wantRevision(t, forge.InstallationKind, saved.ID, 1, byServer(map[string]string{
		"forgeConnectionID": connection.ID, "externalID": "1",
		fieldAccount: accountName, fieldState: string(forge.InstallationActive),
	}))
	env.first.wantEvents(t, "", forge.InstallationKind, saved.ID, "1")

	save := func(installation forge.Installation) forge.Installation {
		installation.ID = ""
		got, err := env.first.installations.Save(t.Context(), installation)
		must(t, err)

		return got
	}

	before := env.first.times(t)
	if again := save(saved); again != saved {
		t.Errorf("saved again %+v, want %+v", again, saved)
	}

	env.first.wantRows(t, "1 1 0 0 2 2")

	if after := env.first.times(t); after != before {
		t.Errorf("record %s after a save of the same, want %s", after, before)
	}

	checkChanges(t, env, saved, save)
	env.first.wantRows(t, "1 1 0 0 5 5")
	env.first.wantEvents(t, "", forge.InstallationKind, saved.ID, "4")

	for _, unknown := range []string{"", typeid.New("forge_connection", time.Now(), idbytes.New())} {
		wanted := saved
		wanted.ID, wanted.ConnectionID = "", unknown
		_, err := env.first.installations.Save(t.Context(), wanted)
		wantError(t, err, forge.ErrConnectionUnknown)
	}

	env.first.wantRows(t, "1 1 0 0 5 5")
}

// secondRevision is that of the first change to a record.
const secondRevision = 2

// checkChanges saves another name and state of an installation, one after the
// other, and reads the revision of each.
func checkChanges(
	t *testing.T, env world, saved forge.Installation,
	save func(forge.Installation) forge.Installation,
) {
	t.Helper()

	for index, change := range []struct {
		account string
		state   forge.InstallationState
		fields  map[string]string
	}{
		{renamed, forge.InstallationActive, map[string]string{fieldAccount: renamed}},
		{renamed, forge.InstallationRemoved, map[string]string{fieldState: "removed"}},
		{accountName, forge.InstallationActive, map[string]string{
			fieldAccount: accountName, fieldState: "active",
		}},
	} {
		wanted := saved
		wanted.Account, wanted.State = change.account, change.state

		if got := save(wanted); got != wanted {
			t.Errorf("saved %+v, want %+v", got, wanted)
		}

		env.first.wantRevision(
			t,
			forge.InstallationKind,
			saved.ID,
			index+secondRevision,
			byServer(change.fields),
		)
	}
}

// atOnce has both servers do their work at the same time.
func (env world) atOnce(work func(index int, one server)) {
	var group sync.WaitGroup

	for index, one := range []server{env.first, env.second} {
		group.Go(func() { work(index, one) })
	}

	group.Wait()
}

// rounds is how often a check races two servers.
const rounds = 10

func checkSavesAtOnce(t *testing.T, env world) {
	t.Helper()

	connection, _ := env.first.installed(t, forgeAddress, "0a", forge.InstallationActive)

	for round := range rounds {
		wanted := forge.Installation{
			ID: "", ConnectionID: connection.ID, ExternalID: external(round),
			Account: accountName, State: forge.InstallationActive,
		}

		var (
			saved    [2]forge.Installation
			failures [2]error
		)

		env.atOnce(func(index int, one server) {
			saved[index], failures[index] = one.installations.Save(t.Context(), wanted)
		})
		must(t, failures[0])
		must(t, failures[1])

		if saved[0] != saved[1] {
			t.Fatalf("two saves of one installation: %+v and %+v", saved[0], saved[1])
		}

		wanted.State = forge.InstallationRemoved

		env.atOnce(func(index int, one server) {
			saved[index], failures[index] = one.installations.Save(t.Context(), wanted)
		})
		must(t, failures[0])
		must(t, failures[1])
		env.first.wantEvents(t, "", forge.InstallationKind, saved[0].ID, "2")
	}

	// The connection, the first installation, and two revisions of each other one.
	env.first.wantRows(t, "1 11 0 0 22 22")
}

func checkRefusedSaves(t *testing.T, env world) {
	t.Helper()

	allow := env.first.refuseEvents(t, env.postgres, forge.ConnectionKind)
	_, err := env.first.connections.Save(t.Context(),
		forge.Connection{ID: "", Kind: forgeKind, Address: forgeAddress})
	wantText(t, err, "no outbox today")
	env.first.wantRows(t, "0 0 0 0 0 0")
	allow()

	connection, err := env.first.connections.Save(t.Context(),
		forge.Connection{ID: "", Kind: forgeKind, Address: forgeAddress})
	must(t, err)

	wanted := forge.Installation{
		ID: "", ConnectionID: connection.ID, ExternalID: "1",
		Account: accountName, State: forge.InstallationActive,
	}
	allow = env.first.refuseEvents(t, env.postgres, forge.InstallationKind)
	_, err = env.first.installations.Save(t.Context(), wanted)
	wantText(t, err, "no outbox today")
	env.first.wantRows(t, "1 0 0 0 1 1")
	allow()

	_, err = env.first.installations.Save(t.Context(), wanted)
	must(t, err)

	before := env.first.times(t)
	allow = env.first.refuseEvents(t, env.postgres, forge.InstallationKind)

	wanted.State = forge.InstallationRemoved
	_, err = env.first.installations.Save(t.Context(), wanted)
	wantText(t, err, "no outbox today")
	env.first.wantRows(t, "1 1 0 0 2 2")

	if after := env.first.times(t); after != before {
		t.Errorf("record %s after a refused save, want %s", after, before)
	}

	allow()
}
