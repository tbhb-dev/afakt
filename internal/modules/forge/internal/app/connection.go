// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/modules/forge"
	"go.tbhb.dev/afakt/internal/modules/forge/internal/domain"
)

// ConnectionStore keeps the forge connections.
type ConnectionStore interface {
	// SaveConnection inserts a connection unless one has its address, and returns
	// the one that's there. It refuses another kind of forge at that address.
	SaveConnection(
		ctx context.Context, connection forge.Connection, stamp Stamp,
	) (forge.Connection, error)
}

// Connections has the use cases of forge connections.
type Connections struct {
	store ConnectionStore
	now   func() time.Time
}

// NewConnections returns the use cases over a store and a clock.
func NewConnections(store ConnectionStore, now func() time.Time) *Connections {
	return &Connections{store: store, now: now}
}

// Save keeps a connection, as the server syncs it from the forge. It takes one
// without an ID, and returns it with the ID that afakt has for it.
func (c *Connections) Save(
	ctx context.Context, connection forge.Connection,
) (forge.Connection, error) {
	err := saveSynced(ctx, &connection, domain.NormalizeConnection, c.store.SaveConnection, c.now)
	if err != nil {
		return forge.Connection{}, fmt.Errorf("save connection: %w", err)
	}

	return connection, nil
}
