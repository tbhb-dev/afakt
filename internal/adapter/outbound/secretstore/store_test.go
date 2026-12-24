// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//nolint:testpackage // The tests shorten the limit.
package secretstore

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/driver/secret"
)

// memory is a driver in memory. It reports its limit and leaves it to the store.
// It has no lock: a test changes it only while no call of the store reads that.
type memory struct {
	items    map[string][]byte
	maxBytes int
	failure  error                 // Every call but Put fails with it.
	before   func(context.Context) // It runs before Get and List.
}

func newMemory(maxBytes int) *memory {
	return &memory{
		items: map[string][]byte{}, maxBytes: maxBytes, failure: nil,
		before: func(context.Context) {},
	}
}

func (m *memory) Put(_ context.Context, key string, value []byte) error {
	if _, exists := m.items[key]; exists {
		return secret.ErrExists
	}

	m.items[key] = bytes.Clone(value)

	return nil
}

func (m *memory) Get(ctx context.Context, key string) ([]byte, error) {
	m.before(ctx)

	value, exists := m.items[key]
	if !exists || m.failure != nil {
		return nil, cmp.Or(m.failure, secret.ErrNotFound) //nolint:wrapcheck // A driver's own.
	}

	return bytes.Clone(value), nil
}

func (m *memory) Delete(_ context.Context, key string) error {
	if _, exists := m.items[key]; !exists || m.failure != nil {
		return cmp.Or(m.failure, secret.ErrNotFound) //nolint:wrapcheck // A driver's own.
	}

	delete(m.items, key)

	return nil
}

// List gives each key twice, as a keychain's search list can.
func (m *memory) List(ctx context.Context) ([]string, error) {
	m.before(ctx)

	keys := slices.Collect(maps.Keys(m.items))

	return slices.Concat(keys, keys), m.failure
}

func (m *memory) Status(context.Context) (secret.Capabilities, error) {
	can := secret.Capabilities{GuardsPrograms: true, MayPrompt: true, MaxBytes: m.maxBytes}

	return can, m.failure
}

func TestStore(t *testing.T) {
	t.Parallel()

	for _, limit := range []int{0, 16} {
		secretstoretest.Run(t, func(*testing.T) secretstoretest.Fixture {
			driver := newMemory(limit)

			return secretstoretest.Fixture{
				Store:  newStore(driver, slog.New(slog.DiscardHandler)),
				Lock:   func(*testing.T) { driver.failure = secret.ErrLocked },
				Unlock: func(*testing.T) { driver.failure = nil },
			}
		})
	}
}

func TestCorruptItem(t *testing.T) {
	t.Parallel()

	for _, item := range []string{"other\x00made-up", "made-up"} {
		driver := newMemory(0)
		driver.items["key"] = []byte(item)

		value, err := newStore(driver, slog.New(slog.DiscardHandler)).Get(t.Context(), "key")
		if !errors.Is(err, port.ErrSecretStoreDenied) || value != nil {
			t.Errorf("Get of %q = %d bytes, %v, want denied", item, len(value), err)
		}
	}
}

func TestErrors(t *testing.T) {
	t.Parallel()

	for cause, want := range map[error]error{
		secret.ErrNotFound:    port.ErrSecretNotFound,
		secret.ErrExists:      port.ErrSecretExists,
		secret.ErrLocked:      port.ErrSecretStoreLocked,
		secret.ErrDenied:      port.ErrSecretStoreDenied,
		secret.ErrUnavailable: port.ErrSecretStoreUnavailable,
		secret.ErrTooLarge:    port.ErrSecretTooLarge,
		context.Canceled:      port.ErrSecretStoreUnavailable,
		errors.Join(secret.ErrUnavailable, secret.ErrDenied): port.ErrSecretStoreDenied,
	} {
		driver := newMemory(0)
		driver.failure = cause
		values, ctx := newStore(driver, slog.New(slog.DiscardHandler)), t.Context()

		_, get := values.Get(ctx, "key")
		_, list := values.List(ctx, "")
		_, status := values.Status(ctx)
		calls := []error{values.Put(ctx, "key", nil), get, list, status}

		// A missing item counts as deleted, as the suite shows.
		if !errors.Is(cause, secret.ErrNotFound) {
			calls = append(calls, values.Delete(ctx, "key"))
		}

		for i, err := range calls {
			if !errors.Is(err, want) || !strings.Contains(err.Error(), cause.Error()) {
				t.Errorf("call %d on %v = %v, want %v", i, cause, err, want)
			}
		}
	}
}

func TestCancellation(t *testing.T) {
	t.Parallel()

	driver := newMemory(0)
	values := newStore(driver, slog.New(slog.DiscardHandler))
	ctx, cancel := context.WithCancel(t.Context())

	// The caller gives up during the call, and the driver returns that error.
	driver.before = func(call context.Context) {
		cancel()
		<-call.Done()
		driver.failure = call.Err()
	}

	_, during := values.List(ctx, "")

	driver.before = func(context.Context) { t.Error("a call after the cancellation") }

	_, after := values.List(ctx, "")

	for _, err := range []error{during, after} {
		if !errors.Is(err, port.ErrSecretStoreUnavailable) || !errors.Is(err, context.Canceled) {
			t.Errorf("List = %v, want unavailable and cancelled", err)
		}
	}
}

// slow holds a Put until the test takes the item from it.
type slow struct {
	*memory

	wrote chan []byte
}

func (s slow) Put(_ context.Context, _ string, item []byte) error {
	s.wrote <- item

	return nil
}

func TestUnanswered(t *testing.T) {
	t.Parallel()

	driver := slow{newMemory(0), make(chan []byte)}
	// Nobody answers before the test ends.
	driver.before = func(context.Context) { <-t.Context().Done() }
	logged := make(lines, 1)
	values := newStore(driver, slog.New(slog.NewTextHandler(logged, nil)))
	values.limit = 100 * time.Millisecond
	value := []byte("made-up")

	_, listed := values.List(t.Context(), "")
	put := values.Put(t.Context(), "key", value)
	clear(value) // The caller has its buffer back.

	if !errors.Is(listed, port.ErrSecretStoreLocked) || !errors.Is(put, port.ErrSecretStoreLocked) {
		t.Errorf("List = %v, Put = %v, want locked", listed, put)
	}

	// The late Put still writes what it got.
	if item := <-driver.wrote; string(item) != "key\x00made-up" {
		t.Errorf("the late item has %d bytes", len(item))
	}

	line := <-logged
	if !strings.Contains(line, "key=key ") || strings.Contains(line, "made-up") {
		t.Errorf("the late Put logged %q, want the key without the value", line)
	}
}

// lines hands over each line of a log.
type lines chan string

func (l lines) Write(line []byte) (int, error) {
	l <- string(line)

	return len(line), nil
}

func TestPanic(t *testing.T) {
	t.Parallel()

	driver := newMemory(0)
	driver.before = func(context.Context) { panic("made-up value") }

	_, err := newStore(driver, slog.New(slog.DiscardHandler)).Get(t.Context(), "key")
	if !errors.Is(err, port.ErrSecretStoreUnavailable) || strings.Contains(err.Error(), "made-up") {
		t.Fatalf("Get = %v, want unavailable without the panic's value", err)
	}
}
