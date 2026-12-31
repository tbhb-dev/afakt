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

// ConnectionStore keeps the connections.
type ConnectionStore interface {
	// SaveConnection inserts a connection unless its provider has one with
	// its ID at the forge. Of one that's there, it updates the account's name and
	// the state. It writes history and an event only for what changed.
	SaveConnection(
		ctx context.Context, connection forge.Connection, attribution Attribution,
	) (forge.Connection, error)
}

// Connections has the use cases of connections.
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
func (i *Connections) Save(
	ctx context.Context, connection forge.Connection,
) (forge.Connection, error) {
	err := saveSynced(
		ctx,
		&connection,
		domain.NormalizeConnection,
		i.store.SaveConnection,
		i.now,
	)
	if err != nil {
		return forge.Connection{}, fmt.Errorf("save connection: %w", err)
	}

	return connection, nil
}
