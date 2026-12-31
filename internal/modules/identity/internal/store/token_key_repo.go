// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/platform/database"
)

// ReadTokenKeys returns every row, the newest first.
func (s *Store) ReadTokenKeys(ctx context.Context) ([]identity.TokenKey, error) {
	const query = `SELECT key_id, public_key, created_at
		FROM identity_token_keys ORDER BY created_at DESC, key_id DESC`

	querier, err := s.db.Querier(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the token keys: %w", err)
	}

	rows, err := querier.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("read the token keys: %w", err)
	}

	keys, err := scanTokenKeys(rows)
	if err != nil {
		return nil, fmt.Errorf("read the token keys: %w", err)
	}

	return keys, nil
}

func scanTokenKeys(rows *sql.Rows) ([]identity.TokenKey, error) {
	defer func() { _ = rows.Close() }() // rows.Err has what matters.

	var keys []identity.TokenKey

	for rows.Next() {
		var (
			key  identity.TokenKey
			made database.Time
		)

		err := rows.Scan(&key.ID, &key.PublicKey, &made)
		if err != nil {
			return nil, fmt.Errorf("scan a row: %w", err)
		}

		key.MadeAt = made.Time
		keys = append(keys, key)
	}

	err := rows.Err()
	if err != nil {
		return nil, fmt.Errorf("go through the rows: %w", err)
	}

	return keys, nil
}

// InsertTokenKey writes the row of a new key.
func (s *Store) InsertTokenKey(ctx context.Context, key identity.TokenKey) error {
	const query = `INSERT INTO identity_token_keys (id, created_at, key_id, public_key)
		VALUES ($1,$2,$3,$4)`

	row, err := s.newID("tokenkey", key.MadeAt)
	if err != nil {
		return err
	}

	_, err = s.exec(ctx, query, row, s.db.TimeValue(key.MadeAt), key.ID, key.PublicKey)
	if err != nil {
		return fmt.Errorf("write a token key: %w", err)
	}

	return nil
}

// DeleteTokenKey deletes the row of a key. A key without one is no error.
func (s *Store) DeleteTokenKey(ctx context.Context, keyID string) error {
	_, err := s.exec(ctx, "DELETE FROM identity_token_keys WHERE key_id=$1", keyID)
	if err != nil {
		return fmt.Errorf("delete a token key: %w", err)
	}

	return nil
}
