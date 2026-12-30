// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package encrypted

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/domain/secret"
)

const (
	// callLimit bounds each call of the database.
	callLimit = 30 * time.Second
	// settlePause separates the tries to read back a write with an unknown outcome.
	settlePause = time.Second
)

// Rows is the table of encrypted values. records.Store has it.
type Rows interface {
	// InsertSecretValue returns once the row is committed. It fails with
	// secret.ErrSecretExists if the ID has a row. After another error, the row can exist.
	InsertSecretValue(ctx context.Context, id, keyID string, sealed []byte) error
	// ReadSecretValue fails with secret.ErrSecretNotFound if the ID has no row.
	ReadSecretValue(ctx context.Context, id string) (keyID string, sealed []byte, err error)
	DeleteSecretValue(ctx context.Context, id string) error
	SecretValueIDs(ctx context.Context) ([]string, error)
	Connected(ctx context.Context) bool
}

// Store is a secrets.ValueStore. Each value is encrypted with AES-256-GCM, with the
// item's key as additional data, so that it doesn't open in another row.
type Store struct {
	rows  Rows
	key   Key
	pause time.Duration
}

// New returns the store of the values in rows.
func New(rows Rows, key Key) *Store { return &Store{rows: rows, key: key, pause: settlePause} }

// Put writes a new item. After a failed write, it reads the row back, because the
// commit can have happened. If it can't, the channel closes once it could.
func (s *Store) Put(ctx context.Context, key string, value []byte) (<-chan struct{}, error) {
	// #nosec G407 -- NewGCMWithRandomNonce takes no nonce here, and makes its own.
	sealed := s.key.aead.Seal(nil, nil, value, []byte(key))

	bounded, cancel := context.WithTimeout(ctx, callLimit)
	defer cancel()

	err := s.rows.InsertSecretValue(bounded, key, s.key.id, sealed)
	if err == nil || errors.Is(err, secret.ErrSecretExists) {
		return nil, err
	}

	// A caller that gave up still needs to know what happened.
	after := context.WithoutCancel(ctx)
	_, stored, readErr := s.read(after, key)

	var settled chan struct{} // Nil while this write is over.

	switch {
	// The nonce is random, so equal bytes are the ones that this call wrote.
	case readErr == nil && bytes.Equal(stored, sealed):
		return settled, nil
	case readErr == nil:
		return nil, secret.ErrSecretExists
	case errors.Is(readErr, secret.ErrSecretNotFound):
		return nil, unavailable(err)
	}

	settled = make(chan struct{})
	go s.settle(after, key, settled)

	return settled, &secret.PutPendingError{Err: unavailable(errors.Join(err, readErr))}
}

// Get returns the value.
func (s *Store) Get(ctx context.Context, key string) ([]byte, error) {
	keyID, sealed, err := s.read(ctx, key)

	switch {
	case errors.Is(err, secret.ErrSecretNotFound):
		return nil, err
	case err != nil:
		return nil, unavailable(err)
	case keyID != s.key.id:
		return nil, fmt.Errorf("%w: another key encrypted the item of %s",
			secret.ErrSecretStoreDenied, key)
	}

	value, err := s.key.aead.Open(nil, nil, sealed, []byte(key))
	if err != nil {
		return nil, fmt.Errorf("%w: the item of %s doesn't open: %w",
			secret.ErrSecretStoreDenied, key, err)
	}

	return value, nil
}

// Delete deletes the item. Deleting a missing item succeeds.
func (s *Store) Delete(ctx context.Context, key string) error {
	ctx, cancel := context.WithTimeout(ctx, callLimit)
	defer cancel()

	err := s.rows.DeleteSecretValue(ctx, key)
	if err != nil {
		return unavailable(err)
	}

	return nil
}

// List returns the keys that start with prefix, in order.
func (s *Store) List(ctx context.Context, prefix string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, callLimit)
	defer cancel()

	keys, err := s.rows.SecretValueIDs(ctx)
	if err != nil {
		return nil, unavailable(err)
	}

	keys = slices.DeleteFunc(keys, func(key string) bool { return !strings.HasPrefix(key, prefix) })
	slices.Sort(keys)

	return keys, nil
}

// Status reports a store without a prompt or a size limit, and whether the database
// answers.
func (s *Store) Status(ctx context.Context) (secret.StoreCapabilities, error) {
	ctx, cancel := context.WithTimeout(ctx, callLimit)
	defer cancel()

	can := secret.StoreCapabilities{MayPrompt: false, MaxBytes: 0}
	if !s.rows.Connected(ctx) {
		return can, fmt.Errorf("%w: the database doesn't answer", secret.ErrSecretStoreUnavailable)
	}

	return can, nil
}

func (s *Store) read(ctx context.Context, key string) (string, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, callLimit)
	defer cancel()

	return s.rows.ReadSecretValue(ctx, key)
}

// settle closes settled once the database says again what the row has. It only waits
// for that answer, without which the channel mustn't close.
func (s *Store) settle(ctx context.Context, key string, settled chan<- struct{}) {
	defer close(settled)

	for !s.answers(ctx, key) {
		<-time.After(s.pause)
	}
}

func (s *Store) answers(ctx context.Context, key string) bool {
	_, _, err := s.read(ctx, key)

	return err == nil || errors.Is(err, secret.ErrSecretNotFound)
}

func unavailable(err error) error {
	return fmt.Errorf("%w: %w", secret.ErrSecretStoreUnavailable, err)
}
