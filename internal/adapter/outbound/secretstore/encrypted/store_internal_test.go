// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package encrypted

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"errors"
	"fmt"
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
	writes, reads atomic.Int64 // How many more of them fail.
	// late is what a failed write leaves on its way. The next write waits until it's there.
	late   func(sealed []byte) []byte
	coming []byte
	keyID  string
	sealed []byte
}

func (r *failingRows) InsertSecretValue(
	ctx context.Context, _, keyID string, sealed []byte,
) error {
	if r.sealed == nil {
		r.sealed = r.coming
	}

	switch {
	case r.writes.Add(-1) >= 0:
		if r.late != nil {
			r.keyID, r.coming = keyID, r.late(slices.Clone(sealed))
		}

		return errors.Join(errDown, ctx.Err())
	case r.sealed != nil:
		return secret.ErrSecretExists
	default:
		r.keyID, r.sealed = keyID, slices.Clone(sealed)

		return nil
	}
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

func (*failingRows) DeleteSecretValue(context.Context, string) error { return errDown }

func (*failingRows) SecretValueIDs(context.Context) ([]string, error) { return nil, errDown }

func (*failingRows) Connected(context.Context) bool { return false }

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

// A failed write can still commit after Put has looked, so Put repeats it.
func TestPutRepeats(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		late func([]byte) []byte
		want error
	}{
		"commits late":  {late: func(sealed []byte) []byte { return sealed }, want: nil},
		"never commits": {late: nil, want: nil},
		"another's": {
			late: func([]byte) []byte { return []byte("x") }, want: secret.ErrSecretExists,
		},
	} {
		var rows failingRows

		rows.late = test.late
		rows.writes.Store(1)
		// A caller that gave up still learns what happened.
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		store := testStore(t, &rows)

		settled, err := store.Put(ctx, item, []byte(value))
		if settled != nil || !errors.Is(err, test.want) {
			t.Errorf("%s: %v, pending %t, want %v", name, err, settled != nil, test.want)
		}

		got, err := store.Get(t.Context(), item)
		if saved := err == nil && string(got) == value; saved != (test.want == nil) {
			t.Errorf("%s: saved %t, %v", name, saved, err)
		}
	}
}

func TestPutPending(t *testing.T) {
	t.Parallel()

	var rows failingRows

	rows.late = func(sealed []byte) []byte { return sealed }
	rows.writes.Store(3) // Put's two tries and one of the goroutine.
	rows.reads.Store(1)

	store := testStore(t, &rows)
	settled, err := store.Put(t.Context(), item, []byte(value))

	_, pending := errors.AsType[*secret.PutPendingError](err)
	if settled == nil || !pending || !errors.Is(err, secret.ErrSecretStoreUnavailable) ||
		strings.Contains(fmt.Sprint(err), value) {
		t.Fatalf("Put() = %v, settled %v", err, settled)
	}

	select {
	case <-settled:
	case <-time.After(10 * time.Second):
		t.Fatal("never settled")
	}

	got, err := store.Get(t.Context(), item)
	if err != nil || string(got) != value {
		t.Errorf("settled without the value: %v", err)
	}
}

// A database that doesn't answer never makes an item look missing.
func TestDatabaseDown(t *testing.T) {
	t.Parallel()

	var rows failingRows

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
