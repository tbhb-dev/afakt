// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package encrypted

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/secret"
)

const item, value = "afakt/d/s/1", "made-up-value-77b1"

var errDown = errors.New("connection refused")

// failingRows is a table whose writes and reads can fail. It keeps at most one row.
type failingRows struct {
	insert error        // What a write returns.
	lost   bool         // The row isn't written.
	other  []byte       // Another writer's row, which the table has instead.
	reads  atomic.Int64 // How many more reads fail.
	keyID  string
	sealed []byte
}

func (r *failingRows) InsertSecretValue(
	ctx context.Context, _, keyID string, sealed []byte,
) error {
	if !r.lost {
		r.keyID, r.sealed = keyID, slices.Clone(sealed)
	}

	if r.other != nil {
		r.sealed = r.other
	}

	return errors.Join(r.insert, ctx.Err())
}

func (r *failingRows) ReadSecretValue(context.Context, string) (string, []byte, error) {
	switch {
	case r.reads.Add(-1) >= 0:
		return "", nil, errDown
	case r.sealed == nil:
		return "", nil, secret.ErrSecretNotFound
	default:
		return r.keyID, r.sealed, nil
	}
}

func (r *failingRows) DeleteSecretValue(context.Context, string) error { return r.insert }

func (r *failingRows) SecretValueIDs(context.Context) ([]string, error) { return nil, r.insert }

func (r *failingRows) Connected(context.Context) bool { return r.insert == nil }

func testStore(t *testing.T, rows Rows) *Store {
	t.Helper()

	block, err := aes.NewCipher(make([]byte, keySize))
	if err != nil {
		t.Fatal(err)
	}

	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		t.Fatal(err)
	}

	store := New(rows, Key{aead: aead, id: "test"})
	store.pause = time.Millisecond

	return store
}

// A write whose commit can have happened is read back.
func TestPutReadsBack(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		insert, want error
		lost         bool
		other        []byte
	}{
		"committed":     {insert: errDown, want: nil, lost: false, other: nil},
		"not committed": {insert: errDown, want: secret.ErrSecretStoreUnavailable, lost: true, other: nil},
		"another's":     {insert: errDown, want: secret.ErrSecretExists, lost: false, other: []byte("x")},
		"taken": {
			insert: secret.ErrSecretExists, want: secret.ErrSecretExists, lost: true, other: nil,
		},
	} {
		var rows failingRows

		rows.insert, rows.lost, rows.other = test.insert, test.lost, test.other
		// A caller that gave up still learns what happened.
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		settled, err := testStore(t, &rows).Put(ctx, item, []byte(value))
		if settled != nil || !errors.Is(err, test.want) {
			t.Errorf("%s: %v, pending %t, want %v", name, err, settled != nil, test.want)
		}

		if err != nil && strings.Contains(err.Error(), value) {
			t.Errorf("%s: the value is in the error: %v", name, err)
		}
	}
}

func TestPutPending(t *testing.T) {
	t.Parallel()

	var rows failingRows

	rows.insert = errDown
	rows.reads.Store(3) // The read back and two tries.

	settled, err := testStore(t, &rows).Put(t.Context(), item, []byte(value))

	_, pending := errors.AsType[*secret.PutPendingError](err)
	if settled == nil || !pending || !errors.Is(err, secret.ErrSecretStoreUnavailable) {
		t.Fatalf("Put() = %v, settled %v", err, settled)
	}

	select {
	case <-settled:
	case <-time.After(10 * time.Second):
		t.Fatal("never settled")
	}

	if left := rows.reads.Load(); left >= 0 {
		t.Errorf("settled with %d reads that would still fail", left)
	}
}

// A database that doesn't answer never makes an item look missing.
func TestDatabaseDown(t *testing.T) {
	t.Parallel()

	var rows failingRows

	rows.insert = errDown
	rows.reads.Store(1)

	store, ctx := testStore(t, &rows), t.Context()
	_, get := store.Get(ctx, item)
	_, list := store.List(ctx, "afakt/")
	_, status := store.Status(ctx)

	for name, err := range map[string]error{
		"Get": get, "List": list, "Status": status, "Delete": store.Delete(ctx, item),
	} {
		if !errors.Is(err, secret.ErrSecretStoreUnavailable) ||
			errors.Is(err, secret.ErrSecretNotFound) {
			t.Errorf("%s = %v, want unavailable", name, err)
		}
	}
}
