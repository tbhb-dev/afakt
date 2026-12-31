// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/secrets"
)

// InsertSecretValue writes a new row, and returns once it's committed. It fails with
// secrets.ErrSecretExists if the key has a row. After another error, the row can exist.
func (s Store) InsertSecretValue(ctx context.Context, itemKey, keyID string, sealed []byte) error {
	const query = `INSERT INTO secret_values (item_key, key_id, value_sealed)
		VALUES ($1,$2,$3) ON CONFLICT (item_key) DO NOTHING`

	querier, err := s.db.Querier(ctx)
	if err != nil {
		return fmt.Errorf("write secret value: %w", err)
	}

	// Without RETURNING, because SQLite commits after the row that it returns, and a
	// failed commit could then go unnoticed.
	result, err := querier.ExecContext(ctx, query, itemKey, keyID, sealed)
	if err != nil {
		return fmt.Errorf("write secret value: %w", err)
	}

	rows, err := result.RowsAffected()
	switch {
	case err != nil:
		return fmt.Errorf("write secret value: %w", err)
	case rows == 0:
		return secrets.ErrSecretExists
	default:
		return nil
	}
}

var errTried = errors.New("the write worked")

// CheckSecretValueWrite writes a row in a transaction that it rolls back, because a
// database can answer and still refuse writes.
func (s Store) CheckSecretValueWrite(ctx context.Context) error {
	const query = "INSERT INTO secret_values (item_key, key_id, value_sealed) VALUES ($1,$1,$2)"

	err := s.db.InTx(ctx, func(ctx context.Context) error {
		transaction, err := s.db.Tx(ctx)
		if err == nil {
			_, err = transaction.ExecContext(ctx, query, "check", []byte{})
		}

		if err != nil {
			return fmt.Errorf("%w", err)
		}

		return errTried
	})
	if errors.Is(err, errTried) {
		return nil
	}

	return fmt.Errorf("try to write a secret value: %w", err)
}

// ReadSecretValue returns a row, or secrets.ErrSecretNotFound.
func (s Store) ReadSecretValue(ctx context.Context, itemKey string) (string, []byte, error) {
	const query = "SELECT key_id, value_sealed FROM secret_values WHERE item_key=$1"

	var (
		keyID  string
		sealed []byte
	)

	querier, err := s.db.Querier(ctx)
	if err == nil {
		err = querier.QueryRowContext(ctx, query, itemKey).Scan(&keyID, &sealed)
	}

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "", nil, secrets.ErrSecretNotFound
	case err != nil:
		return "", nil, fmt.Errorf("read secret value: %w", err)
	default:
		return keyID, sealed, nil
	}
}

// DeleteSecretValue deletes a row, if there's one.
func (s Store) DeleteSecretValue(ctx context.Context, itemKey string) error {
	querier, err := s.db.Querier(ctx)
	if err == nil {
		_, err = querier.ExecContext(ctx, "DELETE FROM secret_values WHERE item_key=$1", itemKey)
	}

	if err != nil {
		return fmt.Errorf("delete secret value: %w", err)
	}

	return nil
}

// SecretValueIDs returns the IDs of all rows, in no order.
func (s Store) SecretValueIDs(ctx context.Context) ([]string, error) {
	querier, err := s.db.Querier(ctx)
	if err != nil {
		return nil, fmt.Errorf("list secret values: %w", err)
	}

	rows, err := querier.QueryContext(ctx, "SELECT item_key FROM secret_values")
	if err != nil {
		return nil, fmt.Errorf("list secret values: %w", err)
	}

	defer func() { _ = rows.Close() }() // rows.Err has what matters.

	var ids []string

	for rows.Next() {
		var itemKey string

		err = rows.Scan(&itemKey)
		if err != nil {
			return nil, fmt.Errorf("list secret values: %w", err)
		}

		ids = append(ids, itemKey)
	}

	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("list secret values: %w", err)
	}

	return ids, nil
}
