// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secretstoretest

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/port"
)

const (
	// unlimited is the size that the suite tries on a store without a known
	// limit.
	unlimited = 64 << 10
	// next is the version after the first.
	next = 2
)

// Fixture is one empty store under test.
type Fixture struct {
	Store secrets.ValueStore
	// Lock locks the store, so that a person would have to open it.
	Lock func(t *testing.T)
	// Unlock opens it again, so that the case can delete its items.
	Unlock func(t *testing.T)
}

// Run checks the contract of secrets.ValueStore. Each call of open returns a
// fixture without items. All cases use the same keys, so each one deletes its
// items when it ends. All values are made up.
func Run(t *testing.T, open func(t *testing.T) Fixture) {
	t.Helper()

	for name, check := range map[string]func(*testing.T, Fixture){
		"item":   item,
		"list":   list,
		"size":   size,
		"locked": locked,
	} {
		t.Run(name, func(t *testing.T) { check(t, open(t)) })
	}
}

func item(t *testing.T, fix Fixture) {
	t.Helper()

	ctx, key := t.Context(), port.SecretKey("deployment", "secret", 1)
	deleteAfter(t, fix.Store, key)

	value := []byte("made-up\x00value\n\xff")

	_, err := fix.Store.Get(ctx, key)
	want(t, "Get of a missing item", err, port.ErrSecretNotFound)
	want(t, "Delete of a missing item", fix.Store.Delete(ctx, key), nil)
	want(t, "Put", fix.Store.Put(ctx, key, value), nil)
	want(t, "second Put", fix.Store.Put(ctx, key, []byte("other")), port.ErrSecretExists)
	holds(t, fix.Store, key, value)
	want(t, "Delete", fix.Store.Delete(ctx, key), nil)

	_, err = fix.Store.Get(ctx, key)
	want(t, "Get after Delete", err, port.ErrSecretNotFound)
	want(t, "Put of an empty value", fix.Store.Put(ctx, key, nil), nil)
	holds(t, fix.Store, key, nil)
}

func list(t *testing.T, fix Fixture) {
	t.Helper()

	ctx := t.Context()
	first := port.SecretKey("deployment", "secret", 1)
	second := port.SecretKey("deployment", "secret", next)
	other := port.SecretKey("other", "secret", 1)

	deleteAfter(t, fix.Store, first, second, other)
	lists(t, fix.Store, "afakt/")

	for _, key := range []string{second, other, first} {
		want(t, "Put", fix.Store.Put(ctx, key, []byte("made-up")), nil)
	}

	lists(t, fix.Store, "afakt/deployment/", first, second)
	lists(t, fix.Store, "afakt/", first, second, other)
}

func size(t *testing.T, fix Fixture) {
	t.Helper()

	can, err := fix.Store.Status(t.Context())
	want(t, "Status", err, nil)

	limit, key := can.MaxBytes, port.SecretKey("deployment", "secret", 1)
	deleteAfter(t, fix.Store, key)

	if limit == 0 {
		limit = unlimited
	} else {
		err = fix.Store.Put(t.Context(), key, make([]byte, limit+1))
		want(t, "Put over the limit", err, port.ErrSecretTooLarge)
	}

	value := bytes.Repeat([]byte("x"), limit)
	want(t, "Put of the largest value", fix.Store.Put(t.Context(), key, value), nil)
	holds(t, fix.Store, key, value)
}

func locked(t *testing.T, fix Fixture) {
	t.Helper()

	key := port.SecretKey("deployment", "secret", 1)
	deleteAfter(t, fix.Store, key)
	want(t, "Put", fix.Store.Put(t.Context(), key, []byte("made-up")), nil)
	fix.Lock(t)
	// Cleanups run last in, first out, so this comes before the deletion.
	t.Cleanup(func() { fix.Unlock(t) })

	// A locked store answers at once, without waiting for a person.
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	_, get := fix.Store.Get(ctx, key)
	_, listed := fix.Store.List(ctx, "afakt/")
	_, status := fix.Store.Status(ctx)

	want(t, "Put", fix.Store.Put(ctx, key, []byte("other")), port.ErrSecretStoreLocked)
	want(t, "Get", get, port.ErrSecretStoreLocked)
	want(t, "Delete", fix.Store.Delete(ctx, key), port.ErrSecretStoreLocked)
	want(t, "List", listed, port.ErrSecretStoreLocked)
	want(t, "Status", status, port.ErrSecretStoreLocked)
	want(t, "deadline", ctx.Err(), nil)
}

// deleteAfter deletes the case's items when it ends, also after a failure.
func deleteAfter(t *testing.T, store secrets.ValueStore, keys ...string) {
	t.Helper()

	t.Cleanup(func() {
		// A cleanup runs after t.Context ends.
		ctx := context.WithoutCancel(t.Context())

		for _, key := range keys {
			err := store.Delete(ctx, key)
			if err != nil {
				t.Errorf("Delete of %s = %v", key, err)
			}
		}
	})
}

func want(t *testing.T, call string, err, target error) {
	t.Helper()

	if !errors.Is(err, target) {
		t.Fatalf("%s = %v, want %v", call, err, target)
	}
}

// holds fails without printing a value, which callers may search output for.
func holds(t *testing.T, store secrets.ValueStore, key string, value []byte) {
	t.Helper()

	got, err := store.Get(t.Context(), key)
	want(t, "Get", err, nil)

	if !bytes.Equal(got, value) {
		t.Fatalf("Get returned %d bytes that differ from the %d written", len(got), len(value))
	}
}

func lists(t *testing.T, store secrets.ValueStore, prefix string, keys ...string) {
	t.Helper()

	got, err := store.List(t.Context(), prefix)
	want(t, "List", err, nil)

	if !slices.Equal(got, keys) {
		t.Fatalf("List(%q) = %q, want %q", prefix, got, keys)
	}
}
