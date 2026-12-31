// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/forge"
	"go.tbhb.dev/afakt/internal/modules/forge/internal/app"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/history"
)

// SaveConnection inserts a connection unless its provider has one with
// its ID at the forge. Of one that's there, it updates the account's name and
// the state. It writes history and an event only for what changed.
func (s *Store) SaveConnection(
	ctx context.Context, connection forge.Connection, attribution app.Attribution,
) (forge.Connection, error) {
	err := s.InTx(ctx, func(ctx context.Context) error {
		return s.saveConnection(ctx, &connection, attribution)
	})
	if err != nil {
		return forge.Connection{}, fmt.Errorf("write connection: %w", err)
	}

	return connection, nil
}

// saveConnection sets the connection's ID.
func (s *Store) saveConnection(
	ctx context.Context, connection *forge.Connection, attribution app.Attribution,
) error {
	transaction, err := s.db.Tx(ctx)
	if err != nil {
		return fmt.Errorf("reach the database: %w", err)
	}

	providerKey, err := s.providerKey(ctx, transaction, connection.ProviderID)
	if err != nil {
		return err
	}

	identifier, key, err := s.newID(forge.ConnectionKind, attribution)
	if err != nil {
		return err
	}

	const insert = `INSERT INTO forge_connections
		(id, created_at, updated_at, forge_provider_id, external_id, account_name, state)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (forge_provider_id, external_id) DO NOTHING RETURNING id`

	at := s.db.TimeValue(attribution.At)

	isNew, err := inserted(ctx, transaction, insert, key, at, at,
		providerKey, connection.ExternalID, connection.Account, connection.State)
	if err != nil {
		return err
	}

	if !isNew {
		return s.updateConnection(ctx, transaction, providerKey, connection, attribution)
	}

	connection.ID = identifier

	return s.record(ctx, revision(forge.ConnectionKind, identifier, "", 1,
		history.Field{Name: "forgeProviderID", Value: connection.ProviderID},
		history.Field{Name: fieldExternalID, Value: connection.ExternalID},
		history.Field{Name: "accountName", Value: connection.Account},
		history.Field{Name: "state", Value: string(connection.State)}), attribution)
}

// providerKey returns the form of a provider's ID that the database keeps.
// Nothing deletes a provider, so one that's there stays.
func (s *Store) providerKey(
	ctx context.Context, transaction database.Querier, providerID string,
) (string, error) {
	key, err := s.db.ID(forge.ProviderKind.IDPrefix(), providerID)
	if err != nil {
		return "", forge.ErrProviderUnknown
	}

	const query = "SELECT id FROM forge_providers WHERE id=$1"

	err = database.WriteOne(
		transaction.QueryRowContext(ctx, query, key),
		forge.ErrProviderUnknown,
	)
	if err != nil {
		return "", fmt.Errorf("find provider: %w", err)
	}

	return key, nil
}

// updateConnection locks the connection that's there, so that two saves
// take turns and each has a revision of its own.
func (s *Store) updateConnection(
	ctx context.Context, transaction database.Querier, providerKey string,
	connection *forge.Connection, attribution app.Attribution,
) error {
	old := *connection

	number, err := s.lockConnection(ctx, transaction, providerKey, &old)
	if err != nil {
		return err
	}

	connection.ID = old.ID

	var changed []history.Field

	if connection.Account != old.Account {
		changed = append(changed, history.Field{Name: "accountName", Value: connection.Account})
	}

	if connection.State != old.State {
		changed = append(changed, history.Field{Name: "state", Value: string(connection.State)})
	}

	if len(changed) == 0 {
		return nil
	}

	key, err := s.db.ID(forge.ConnectionKind.IDPrefix(), connection.ID)
	if err != nil {
		return fmt.Errorf("update connection: %w", err)
	}

	number++

	const update = `UPDATE forge_connections
		SET updated_at=$1, revision=$2, account_name=$3, state=$4 WHERE id=$5`

	_, err = transaction.ExecContext(ctx, update,
		s.db.TimeValue(attribution.At), number, connection.Account, connection.State, key)
	if err != nil {
		return fmt.Errorf("update connection: %w", err)
	}

	return s.record(ctx,
		revision(forge.ConnectionKind, connection.ID, "", number, changed...), attribution)
}

// lockConnection reads the connection of a provider by its ID at the
// forge into connection, and returns its revision. Nothing else changes it
// until the transaction ends.
func (s *Store) lockConnection(
	ctx context.Context, transaction database.Querier, providerKey string,
	connection *forge.Connection,
) (uint64, error) {
	query := `SELECT id, revision, account_name, state FROM forge_connections
		WHERE forge_provider_id=$1 AND external_id=$2` + s.db.ForUpdate()

	var number uint64

	err := transaction.QueryRowContext(ctx, query, providerKey, connection.ExternalID).
		Scan(&connection.ID, &number, &connection.Account, &connection.State)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return 0, forge.ErrConnectionUnknown
	case err != nil:
		return 0, fmt.Errorf("read connection: %w", err)
	default:
		return number, s.publicID(forge.ConnectionKind, &connection.ID)
	}
}

// LockConnection reads the connection that the forge at this address knows
// by this ID, whichever of its providers has it. A forge gives each connection
// an ID of its own, but no constraint holds it to that, so if more than one has
// the ID, it returns forge.ErrInvalid. No save changes the connection until the
// transaction ends.
func (s *Store) LockConnection(
	ctx context.Context, forgeAddress, externalID string,
) (forge.Connection, error) {
	var connection forge.Connection

	transaction, err := s.db.Tx(ctx)
	if err != nil {
		return connection, fmt.Errorf("reach the database: %w", err)
	}

	// No connection moves to another provider, so this read needs no lock.
	const query = `SELECT p.id, count(*) OVER () FROM forge_providers AS p
		JOIN forge_connections AS c ON c.forge_provider_id=p.id
		WHERE p.address=$1 AND c.external_id=$2`

	var (
		providerKey string
		matches     int
	)

	err = transaction.QueryRowContext(ctx, query, forgeAddress, externalID).
		Scan(&providerKey, &matches)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return connection, forge.ErrConnectionUnknown
	case err != nil:
		return connection, fmt.Errorf("find connection: %w", err)
	case matches > 1:
		return connection, fmt.Errorf(
			"%w: connection ID at more than one provider", forge.ErrInvalid,
		)
	}

	connection.ProviderID, connection.ExternalID = providerKey, externalID

	err = s.publicID(forge.ProviderKind, &connection.ProviderID)
	if err != nil {
		return forge.Connection{}, err
	}

	_, err = s.lockConnection(ctx, transaction, providerKey, &connection)
	if err != nil {
		return forge.Connection{}, err
	}

	return connection, nil
}
