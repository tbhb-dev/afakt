// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/forge"
	"go.tbhb.dev/afakt/internal/modules/forge/internal/app"
	"go.tbhb.dev/afakt/internal/platform/history"
)

// SaveConnection inserts a connection unless one has its address, and returns
// the one that's there. It refuses another kind of forge at that address.
func (s *Store) SaveConnection(
	ctx context.Context, connection forge.Connection, stamp app.Stamp,
) (forge.Connection, error) {
	err := s.InTx(ctx, func(ctx context.Context) error {
		return s.saveConnection(ctx, &connection, stamp)
	})
	if err != nil {
		return forge.Connection{}, fmt.Errorf("write connection: %w", err)
	}

	return connection, nil
}

// saveConnection sets the connection's ID.
func (s *Store) saveConnection(
	ctx context.Context, connection *forge.Connection, stamp app.Stamp,
) error {
	transaction, err := s.db.Tx(ctx)
	if err != nil {
		return fmt.Errorf("reach the database: %w", err)
	}

	identifier, key, err := s.newID(forge.ConnectionKind, stamp)
	if err != nil {
		return err
	}

	const insert = `INSERT INTO forge_connections (id, created_at, updated_at, address, kind)
		VALUES ($1,$2,$3,$4,$5) ON CONFLICT (address) DO NOTHING RETURNING id`

	created := s.db.TimeValue(stamp.At)

	isNew, err := inserted(
		ctx,
		transaction,
		insert,
		key,
		created,
		created,
		connection.Address,
		connection.Kind,
	)
	if err != nil {
		return err
	}

	if isNew {
		connection.ID = identifier

		return s.record(ctx, revision(forge.ConnectionKind, identifier, "", 1,
			history.Field{Name: "kind", Value: connection.Kind},
			history.Field{Name: "address", Value: connection.Address}), stamp)
	}

	// A new statement sees what another transaction has just committed.
	const read = "SELECT id, kind FROM forge_connections WHERE address=$1"

	var kind string

	err = transaction.QueryRowContext(ctx, read, connection.Address).Scan(&connection.ID, &kind)
	if err != nil {
		return fmt.Errorf("read connection: %w", err)
	}

	if kind != connection.Kind {
		return fmt.Errorf("%w: forge kind", forge.ErrInvalid)
	}

	return s.publicID(forge.ConnectionKind, &connection.ID)
}
