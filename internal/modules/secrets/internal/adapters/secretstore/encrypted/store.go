// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package encrypted

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"go.tbhb.dev/afakt/internal/modules/secrets"
)

// Rows is the table of encrypted values. records.Store has it.
type Rows interface {
	// InsertSecretValue returns once the row is committed. It fails with
	// secrets.ErrSecretExists if the ID has a row. After another error, the row can exist.
	InsertSecretValue(ctx context.Context, id, keyID string, sealed []byte) error
	// ReadSecretValue fails with secrets.ErrSecretNotFound if the ID has no row.
	ReadSecretValue(ctx context.Context, id string) (keyID string, sealed []byte, err error)
	DeleteSecretValue(ctx context.Context, id string) error
	SecretValueIDs(ctx context.Context) ([]string, error)
	// CheckSecretValueWrite tries a write, and leaves nothing behind.
	CheckSecretValueWrite(ctx context.Context) error
}

// Store is an app.ValueStore. Each value is encrypted with AES-256-GCM, with the
// item's key as additional data, so that it doesn't open in another row.
type Store struct {
	rows Rows
	key  Key
}

// New returns the store of the values in rows.
func New(rows Rows, key Key) *Store { return &Store{rows: rows, key: key} }

// Put writes a new item. After an error of the database, the write can still commit.
// The store never overwrites an item, so that one does no harm.
func (s *Store) Put(ctx context.Context, key string, value []byte) (<-chan struct{}, error) {
	// #nosec G407 -- NewGCMWithRandomNonce takes no nonce here, and makes its own.
	sealed := s.key.aead.Seal(nil, nil, value, []byte(key))

	err := s.rows.InsertSecretValue(ctx, key, s.key.id, sealed)
	if err == nil || errors.Is(err, secrets.ErrSecretExists) {
		return nil, err
	}

	return nil, unavailable(err)
}

// Get returns the value.
func (s *Store) Get(ctx context.Context, key string) ([]byte, error) {
	keyID, sealed, err := s.rows.ReadSecretValue(ctx, key)

	switch {
	case errors.Is(err, secrets.ErrSecretNotFound):
		return nil, err
	case err != nil:
		return nil, unavailable(err)
	case keyID != s.key.id:
		return nil, fmt.Errorf("%w: another key encrypted the item of %s",
			secrets.ErrSecretStoreDenied, key)
	}

	value, err := s.key.aead.Open(nil, nil, sealed, []byte(key))
	if err != nil {
		return nil, fmt.Errorf("%w: the item of %s doesn't open: %w",
			secrets.ErrSecretStoreDenied, key, err)
	}

	return value, nil
}

// Delete deletes the item. Deleting a missing item succeeds.
func (s *Store) Delete(ctx context.Context, key string) error {
	err := s.rows.DeleteSecretValue(ctx, key)
	if err != nil {
		return unavailable(err)
	}

	return nil
}

// List returns the keys that start with prefix, in order.
func (s *Store) List(ctx context.Context, prefix string) ([]string, error) {
	keys, err := s.rows.SecretValueIDs(ctx)
	if err != nil {
		return nil, unavailable(err)
	}

	keys = slices.DeleteFunc(keys, func(key string) bool { return !strings.HasPrefix(key, prefix) })
	slices.Sort(keys)

	return keys, nil
}

// Status reports a store without a prompt or a size limit, and whether the database
// takes a write.
func (s *Store) Status(ctx context.Context) (secrets.StoreCapabilities, error) {
	can := secrets.StoreCapabilities{MayPrompt: false, MaxBytes: 0}

	err := s.rows.CheckSecretValueWrite(ctx)
	if err != nil {
		return can, unavailable(err)
	}

	return can, nil
}

func unavailable(err error) error {
	return fmt.Errorf("%w: %w", secrets.ErrSecretStoreUnavailable, err)
}
