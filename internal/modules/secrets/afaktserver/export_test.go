// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver

import (
	"maps"
	"slices"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/app"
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
