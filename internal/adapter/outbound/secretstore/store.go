// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secretstore

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/driver/secret"
	"go.tbhb.dev/afakt/internal/support/safego"
)

// promptLimit bounds a call that waits for a person to answer a window.
const promptLimit = 30 * time.Second

const foreignItem = "%w: the item of %s belongs to another key"

// store gives a host's driver the contract of port.SecretValueStore.
type store struct {
	driver secret.Driver
	log    *slog.Logger
	limit  time.Duration
}

// New returns the store that driver keeps.
//
//nolint:ireturn // Callers get the port.
func New(driver secret.Driver, log *slog.Logger) port.SecretValueStore {
	return newStore(driver, log)
}

func newStore(driver secret.Driver, log *slog.Logger) *store {
	return &store{driver: driver, log: log, limit: promptLimit}
}

// Put writes a new item. The item repeats its key in front of the value, so
// that Get notices contents that belong to another key.
func (s *store) Put(ctx context.Context, key string, value []byte) error {
	// Both are taken here, because a late call runs on after the caller has its
	// value back.
	item, size := slices.Concat([]byte(key), []byte{0}, value), len(value)

	_, err := bounded(ctx, s, func(ctx context.Context) (struct{}, error) {
		can, err := s.driver.Status(ctx)
		if err == nil && can.MaxBytes > 0 && size > can.MaxBytes {
			err = secret.ErrTooLarge
		}

		if err == nil {
			err = s.driver.Put(ctx, key, item)
			if ctx.Err() != nil {
				s.log.WarnContext(ctx, "secret write ended after its call", "key", key, "error", err)
			}
		}

		return struct{}{}, err //nolint:wrapcheck // translate gives it its kind.
	})

	return err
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
		return nil, fmt.Errorf(foreignItem, port.ErrSecretStoreDenied, key)
	}

	return value, nil
}

// Delete deletes the item. Deleting a missing item succeeds.
func (s *store) Delete(ctx context.Context, key string) error {
	_, err := bounded(ctx, s, func(ctx context.Context) (struct{}, error) {
		return struct{}{}, s.driver.Delete(ctx, key)
	})
	if errors.Is(err, port.ErrSecretNotFound) {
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
func (s *store) Status(ctx context.Context) (port.SecretValueStoreCapabilities, error) {
	can, err := bounded(ctx, s, s.driver.Status)

	return port.SecretValueStoreCapabilities(can), err
}

// bounded runs use, which calls the driver. A native call can't be cancelled, so
// one that outlasts its limit finishes on its own, and a late Put still writes
// its item. A call that nobody answers within the store's limit reports locked,
// because a person has to act first. A panic reports unavailable, without its
// value, which can hold a secret.
//
//nolint:ireturn // The result has the type that the caller chose.
func bounded[T any](
	parent context.Context,
	s *store,
	use func(context.Context) (T, error),
) (T, error) {
	ctx, cancel := context.WithTimeout(parent, s.limit)
	defer cancel()

	var none T

	// failed is read only after a run that ended.
	var failed error

	if ctx.Err() == nil {
		got, err := safego.Run(ctx, func(ctx context.Context) (T, error) {
			value, err := use(ctx)
			failed = err

			return value, nil
		})
		if errors.Is(err, safego.ErrPanic) {
			return none, fmt.Errorf("%w: %w", port.ErrSecretStoreUnavailable, err)
		}

		// A driver that heeds ctx returns its error, which is no answer either.
		if err == nil && (ctx.Err() == nil || !errors.Is(failed, ctx.Err())) {
			return got, translate(failed)
		}
	}

	if parent.Err() == nil {
		return none, fmt.Errorf("%w: nobody answered", port.ErrSecretStoreLocked)
	}

	return none, errors.Join(port.ErrSecretStoreUnavailable, parent.Err())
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

	var kind error

	switch {
	case errors.Is(err, secret.ErrNotFound):
		kind = port.ErrSecretNotFound
	case errors.Is(err, secret.ErrExists):
		kind = port.ErrSecretExists
	case errors.Is(err, secret.ErrLocked):
		kind = port.ErrSecretStoreLocked
	case errors.Is(err, secret.ErrDenied):
		kind = port.ErrSecretStoreDenied
	case errors.Is(err, secret.ErrUnavailable):
		kind = port.ErrSecretStoreUnavailable
	case errors.Is(err, secret.ErrTooLarge):
		kind = port.ErrSecretTooLarge
	default:
		return fmt.Errorf("%w: %w", port.ErrSecretStoreUnavailable, err)
	}

	return failure{kind: kind, cause: err}
}
