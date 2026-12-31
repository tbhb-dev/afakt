// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver

import (
	"maps"
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/app"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/domain"
)

// Creator is what saves a new secret once the module has started. No route of the server
// reaches it yet.
func (m *Module) Creator() *app.Creator {
	_, creator, err := m.services.Get()
	if err != nil {
		panic(err)
	}

	return creator
}

// ProvidedTypes are the types that the module can create, sorted.
func (m *Module) ProvidedTypes() []secrets.Type {
	return slices.Sorted(maps.Keys(m.providers))
}

// LeaveOrphan puts a value into the store as an interrupted create does, and returns the
// deployment's ID and the value's key.
func (m *Module) LeaveOrphan(t *testing.T, secretID string) (string, string) {
	t.Helper()

	deployment, err := m.database.DeploymentID(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	key := domain.Key(deployment, secretID, 1)

	_, err = m.values.Put(t.Context(), key, []byte("left behind"))
	if err != nil {
		t.Fatal(err)
	}

	return deployment, key
}

// Items are the keys in the module's store of values that start with prefix.
func (m *Module) Items(t *testing.T, prefix string) []string {
	t.Helper()

	keys, err := m.values.List(t.Context(), prefix)
	if err != nil {
		t.Fatal(err)
	}

	return keys
}
