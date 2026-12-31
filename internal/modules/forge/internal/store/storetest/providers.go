// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"errors"
	"fmt"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/forge"
)

// checkTwoProviders gives one address two providers, each with a connection of
// its own, and adds a repository through each.
func checkTwoProviders(t *testing.T, env world) {
	t.Helper()

	project := env.projects.add().ID

	var (
		providers   [2]forge.Provider
		connections [2]forge.Connection
	)

	for index, one := range []struct{ app, connection string }{{appID, "1"}, {otherAppID, "2"}} {
		provider, err := env.first.providers.Save(t.Context(),
			newProvider(forgeKind, forgeAddress, one.app))
		must(t, err)

		connections[index], err = env.first.connections.Save(t.Context(), forge.Connection{
			ID: "", ProviderID: provider.ID, ExternalID: one.connection,
			Account: accountName, State: forge.ConnectionActive,
		})
		must(t, err)

		providers[index] = provider
	}

	if providers[0].ID == providers[1].ID {
		t.Fatalf("two programs share the provider %+v", providers[0])
	}

	env.first.wantRows(t, "2 2 0 0 4 4")

	for index, external := range []string{"10", "11"} {
		added, err := env.add(t, project,
			newRepository(forgeAddress, connections[index].ExternalID, external))
		must(t, err)

		if added.Provider != providers[index] || added.Connection != connections[index] {
			t.Errorf("added %+v, want the provider %+v", added, providers[index])
		}
	}

	// A repository is at one forge, whichever provider reaches it.
	_, err := env.add(t, project, newRepository(forgeAddress, "2", "10"))
	wantError(t, err, forge.ErrRepositoryTaken)

	again, err := env.second.providers.Save(t.Context(),
		newProvider(forgeKind, forgeAddress, otherAppID))
	must(t, err)

	if again != providers[1] {
		t.Errorf("saved again %+v, want %+v", again, providers[1])
	}

	_, err = env.first.providers.Save(t.Context(), newProvider("other", forgeAddress, "300"))
	wantError(t, err, forge.ErrInvalid)

	env.first.wantRows(t, "2 2 2 2 8 8")
}

// checkSharedConnectionID gives a connection of each of two providers at one
// address the same ID, so that an add can't tell which one it means.
func checkSharedConnectionID(t *testing.T, env world) {
	t.Helper()

	project := env.projects.add().ID

	for _, app := range []string{appID, otherAppID} {
		provider, err := env.first.providers.Save(t.Context(),
			newProvider(forgeKind, forgeAddress, app))
		must(t, err)

		_, err = env.first.connections.Save(t.Context(), forge.Connection{
			ID: "", ProviderID: provider.ID, ExternalID: "1",
			Account: accountName, State: forge.ConnectionActive,
		})
		must(t, err)
	}

	_, err := env.add(t, project, newRepository(forgeAddress, "1", "10"))
	wantError(t, err, forge.ErrInvalid)
	wantText(t, err, "more than one provider")

	env.first.wantRows(t, "2 2 0 0 4 4")
}

// checkKindsAtOnce has two servers save two kinds of forge at one new address at
// the same time, with a provider each. No constraint settles that, only the
// order of the saves.
func checkKindsAtOnce(t *testing.T, env world) {
	t.Helper()

	for round := range rounds {
		address := fmt.Sprintf("https://r%d.test", round)

		var failures [2]error

		env.atOnce(func(index int, one server) {
			wanted := []forge.Provider{
				newProvider(forgeKind, address, appID),
				newProvider("other", address, otherAppID),
			}
			_, failures[index] = one.providers.Save(t.Context(), wanted[index])
		})

		refused := failures[0]
		if refused == nil {
			refused = failures[1]
		}

		if (failures[0] == nil) == (failures[1] == nil) || !errors.Is(refused, forge.ErrInvalid) {
			t.Fatalf("two kinds of forge at %s: %v", address, failures)
		}
	}

	env.first.wantRows(t, "10 0 0 0 10 10")
}
