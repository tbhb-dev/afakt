// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secretstore

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/secretstore/osdrivers/host"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/secretstore/osdrivers/secret"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/app"
	"go.tbhb.dev/afakt/internal/platform/safego"
)

// promptLimit bounds a call that waits for a person to answer a window.
const promptLimit = 30 * time.Second

const foreignItem = "%w: the item of %s belongs to another key"

// store gives a host's driver the contract of secrets.ValueStore.
type store struct {
	driver secret.Driver
	limit  time.Duration
}

// New returns a store that uses the native driver.
func New() app.ValueStore { return newStore(host.New()) } //nolint:ireturn // The app defines the store interface.

// NewWithDriver returns a store that uses driver, including a test keychain.
//
//nolint:ireturn // Lets tests exercise the application store contract.
func NewWithDriver(driver secret.Driver) app.ValueStore {
	return newStore(driver)
}

func newStore(driver secret.Driver) *store { return &store{driver: driver, limit: promptLimit} }

// Put writes a new item. The item repeats its key in front of the value, so
// that Get notices contents that belong to another key.
func (s *store) Put(
	ctx context.Context, key string, value []byte,
) (<-chan struct{}, error) {
	// Both are taken here, because a late call runs on after the caller has its
	// value back.
	item, size := slices.Concat([]byte(key), []byte{0}, value), len(value)
	settled := make(chan struct{})

	_, err := bounded(ctx, s, func(ctx context.Context) (struct{}, error) {
		can, err := s.driver.Status(ctx)
		if err == nil && can.MaxBytes > 0 && size > can.MaxBytes {
			err = secret.ErrTooLarge
		}

		if err == nil {
			err = s.driver.Put(ctx, key, item)
		}

		return struct{}{}, err
	}, settled)

	select {
	case <-settled:
		return nil, err
	default:
		return settled, &secrets.PutPendingError{Err: err}
	}
}

// Get returns the value.
func (s *store) Get(ctx context.Context, key string) ([]byte, error) {
	item, err := bounded(ctx, s, func(ctx context.Context) ([]byte, error) {
		return s.driver.Get(ctx, key)
	})
	if err != nil {
		return nil, err
	}

	value, ok := bytes.CutPrefix(item, append([]byte(key), 0))
	if !ok {
		return nil, fmt.Errorf(foreignItem, secrets.ErrSecretStoreDenied, key)
	}

	return value, nil
}

// Delete deletes the item. Deleting a missing item succeeds.
func (s *store) Delete(ctx context.Context, key string) error {
	_, err := bounded(ctx, s, func(ctx context.Context) (struct{}, error) {
		return struct{}{}, s.driver.Delete(ctx, key)
	})
	if errors.Is(err, secrets.ErrSecretNotFound) {
		return nil
	}

	return err
}

// List returns the keys that start with prefix, in order.
func (s *store) List(ctx context.Context, prefix string) ([]string, error) {
	keys, err := bounded(ctx, s, s.driver.List)
	if err != nil {
		return nil, err
	}

	keys = slices.DeleteFunc(keys, func(key string) bool { return !strings.HasPrefix(key, prefix) })
	slices.Sort(keys)

	return slices.Compact(keys), nil
}

// Status reports the store's capabilities and whether it works.
func (s *store) Status(ctx context.Context) (secrets.StoreCapabilities, error) {
	can, err := bounded(ctx, s, s.driver.Status)

	return secrets.StoreCapabilities(can), err
}

// bounded runs use, which calls the driver. A native call can't be cancelled, so
// one that outlasts its limit finishes on its own, and a late Put still writes
// its item. A call without an answer within the store's limit reports
// unanswered, and not locked, because the store can be open behind a window that
// waits for a person. A panic reports unavailable, without its value, which can
// hold a secret.
//
//nolint:ireturn // The result has the type that the caller chose.
func bounded[T any](
	parent context.Context,
	s *store,
	use func(context.Context) (T, error),
	settled ...chan struct{},
) (T, error) {
	ctx, cancel := context.WithTimeout(parent, s.limit)
	defer cancel()

	var none T

	// failed is read only after a run that ended.
	var failed error

	if ctx.Err() == nil {
		got, err := safego.Run(ctx, func(ctx context.Context) (T, error) {
			for _, done := range settled {
				defer close(done)
			}

			value, err := use(ctx)
			failed = err

			return value, nil
		})
		if errors.Is(err, safego.ErrPanic) {
			return none, fmt.Errorf("%w: %w", secrets.ErrSecretStoreUnavailable, err)
		}

		// A driver that heeds ctx returns its error, which is no answer either.
		if err == nil && (ctx.Err() == nil || !errors.Is(failed, ctx.Err())) {
			return got, translate(failed)
		}
	} else {
		for _, done := range settled {
			close(done)
		}
	}

	if parent.Err() == nil {
		return none, secrets.ErrSecretStoreUnanswered
	}

	return none, errors.Join(secrets.ErrSecretStoreUnavailable, parent.Err())
}

// failure gives a driver's error the port's kind, and keeps its message.
type failure struct{ kind, cause error }

func (f failure) Error() string   { return f.cause.Error() }
func (f failure) Unwrap() []error { return []error{f.kind, f.cause} }

// translate turns a driver's failure into the port's.
func translate(err error) error {
	if err == nil {
		return nil
	}

	for from, kind := range map[error]error{
		secret.ErrNotFound:    secrets.ErrSecretNotFound,
		secret.ErrExists:      secrets.ErrSecretExists,
		secret.ErrLocked:      secrets.ErrSecretStoreLocked,
		secret.ErrDenied:      secrets.ErrSecretStoreDenied,
		secret.ErrUnavailable: secrets.ErrSecretStoreUnavailable,
		secret.ErrNoStore:     secrets.ErrNoSecretStore,
		secret.ErrTooLarge:    secrets.ErrSecretTooLarge,
	} {
		if errors.Is(err, from) {
			return failure{kind: kind, cause: err}
		}
	}

	return fmt.Errorf("%w: %w", secrets.ErrSecretStoreUnavailable, err)
}
