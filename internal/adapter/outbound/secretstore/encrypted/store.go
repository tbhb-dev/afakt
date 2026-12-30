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
	// settlePause separates the tries to repeat a write with an unknown outcome.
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

// Put writes a new item. After a write with an unknown outcome, it repeats the write,
// because the first one can still commit. If that fails too, a goroutine goes on with it,
// and the channel closes at its end.
func (s *Store) Put(ctx context.Context, key string, value []byte) (<-chan struct{}, error) {
	// #nosec G407 -- NewGCMWithRandomNonce takes no nonce here, and makes its own.
	sealed := s.key.aead.Seal(nil, nil, value, []byte(key))

	err := s.insert(ctx, key, sealed)
	if err == nil || errors.Is(err, secret.ErrSecretExists) {
		return nil, err
	}

	// A caller that gave up still needs to know what happened.
	after := context.WithoutCancel(ctx)

	again := s.repeat(after, key, sealed)
	if !errors.Is(again, secret.ErrSecretStoreUnavailable) {
		return nil, again
	}

	settled := make(chan struct{})
	go s.settle(after, key, sealed, settled)

	return settled, &secret.PutPendingError{Err: errors.Join(unavailable(err), again)}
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

func (s *Store) insert(ctx context.Context, key string, sealed []byte) error {
	ctx, cancel := context.WithTimeout(ctx, callLimit)
	defer cancel()

	return s.rows.InsertSecretValue(ctx, key, s.key.id, sealed)
}

// repeat writes sealed again. A database lets the second write of a key wait for the
// first, so the outcome is certain unless repeat returns ErrSecretStoreUnavailable. The
// nonce is random, so equal bytes are the ones that this Put wrote.
func (s *Store) repeat(ctx context.Context, key string, sealed []byte) error {
	err := s.insert(ctx, key, sealed)

	switch {
	case err == nil:
		return nil
	case !errors.Is(err, secret.ErrSecretExists):
		return unavailable(err)
	}

	_, stored, readErr := s.read(ctx, key)

	switch {
	case readErr != nil:
		return unavailable(readErr)
	case !bytes.Equal(stored, sealed):
		return err
	default:
		return nil
	}
}

// settle repeats the write until its outcome is certain, and closes settled.
func (s *Store) settle(ctx context.Context, key string, sealed []byte, settled chan<- struct{}) {
	defer close(settled)

	for errors.Is(s.repeat(ctx, key, sealed), secret.ErrSecretStoreUnavailable) {
		<-time.After(s.pause)
	}
}

func unavailable(err error) error {
	return fmt.Errorf("%w: %w", secret.ErrSecretStoreUnavailable, err)
}
