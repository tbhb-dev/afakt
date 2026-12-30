// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/encrypted"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

// madeUpKey returns a key of 32 times fill, read from a file as a server reads it.
func madeUpKey(t *testing.T, fill string) encrypted.Key {
	t.Helper()

	const size, private = 32, 0o600

	path := filepath.Join(t.TempDir(), "key")
	text := base64.StdEncoding.EncodeToString([]byte(strings.Repeat(fill, size)))
	must(t, os.WriteFile(path, []byte(text+"\n"), private))

	key, err := encrypted.ReadKey(path)
	must(t, err)

	return key
}

// limitedRows fails the test for a call of the database that has no time limit.
type limitedRows struct {
	encrypted.Rows

	t *testing.T
}

func (r limitedRows) InsertSecretValue(
	ctx context.Context, itemKey, keyID string, sealed []byte,
) error {
	return r.Rows.InsertSecretValue(r.limited(ctx), itemKey, keyID, sealed)
}

func (r limitedRows) ReadSecretValue(
	ctx context.Context, itemKey string,
) (string, []byte, error) {
	return r.Rows.ReadSecretValue(r.limited(ctx), itemKey)
}

func (r limitedRows) DeleteSecretValue(ctx context.Context, itemKey string) error {
	return r.Rows.DeleteSecretValue(r.limited(ctx), itemKey)
}

func (r limitedRows) SecretValueIDs(ctx context.Context) ([]string, error) {
	return r.Rows.SecretValueIDs(r.limited(ctx))
}

func (r limitedRows) Connected(ctx context.Context) bool {
	return r.Rows.Connected(r.limited(ctx))
}

func (r limitedRows) limited(ctx context.Context) context.Context {
	_, limited := ctx.Deadline()
	if !limited {
		r.t.Error("a call of the database has no time limit")
	}

	return ctx
}

// sealedRows are three items with one made-up value: two of the store's key, and one of
// another key.
type sealedRows struct {
	rows                 encrypted.Rows
	database             *sql.DB
	store                *encrypted.Store
	first, second, other string
}

// SecretValues checks the encrypted store of secret values on a database without one.
// database is a second connection to it.
func SecretValues(t *testing.T, rows encrypted.Rows, database *sql.DB) {
	t.Helper()

	store := encrypted.New(limitedRows{Rows: rows, t: t}, madeUpKey(t, "a"))

	secretstoretest.Run(t, func(*testing.T) secretstoretest.Fixture {
		// The store has no locked state.
		return secretstoretest.Fixture{Store: store, Lock: nil, Unlock: nil}
	})

	sealed := sealedRows{
		rows: rows, database: database, store: store,
		first:  secret.Key("sealed", "secret", 1),
		second: secret.Key("sealed", "swapped", 1),
		other:  secret.Key("sealed", "other", 1),
	}

	for itemKey, under := range map[string]*encrypted.Store{
		sealed.first: store, sealed.second: store,
		sealed.other: encrypted.New(rows, madeUpKey(t, "b")),
	} {
		_, err := under.Put(t.Context(), itemKey, []byte(sealedValue))
		must(t, err)
	}

	sealed.checkTampering(t)

	for _, itemKey := range []string{sealed.first, sealed.second, sealed.other} {
		must(t, store.Delete(t.Context(), itemKey))
	}
}

const sealedValue = "made-up-value-9c4a"

// checkTampering expects that no value opens that another key encrypted, that's in
// another row, or that changed.
func (s sealedRows) checkTampering(t *testing.T) {
	t.Helper()

	keyID, first := s.read(t, s.first)
	_, second := s.read(t, s.second)
	foreignID, foreign := s.read(t, s.other)

	s.denied(t, "another key", s.other)
	// With this key's ID on the row, the cipher is what refuses.
	s.write(t, s.other, keyID, foreign)
	s.denied(t, "another key behind this key's ID", s.other)

	s.write(t, s.first, foreignID, first)
	s.denied(t, "another key's ID", s.first)
	s.write(t, s.first, keyID, second)
	s.write(t, s.second, keyID, first)
	s.denied(t, "a swapped row", s.first)
	s.denied(t, "the other swapped row", s.second)

	changed := bytes.Clone(first)
	if len(changed) == 0 {
		t.Fatal("the row has no value")

		return // for nilaway, which doesn't see that Fatal ends the test
	}

	changed[len(changed)-1] ^= 1
	s.write(t, s.first, keyID, changed)
	s.denied(t, "a changed byte", s.first)
}

func (s sealedRows) denied(t *testing.T, what, itemKey string) {
	t.Helper()

	got, err := s.store.Get(t.Context(), itemKey)
	if got != nil || !errors.Is(err, secret.ErrSecretStoreDenied) {
		t.Errorf("%s: %d bytes, %v, want denied", what, len(got), err)
	}
}

// read returns a row, and expects a key ID there and no value in plain text.
func (s sealedRows) read(t *testing.T, itemKey string) (string, []byte) {
	t.Helper()

	keyID, sealed, err := s.rows.ReadSecretValue(t.Context(), itemKey)
	must(t, err)

	if bytes.Contains(sealed, []byte(sealedValue)) || keyID == "" {
		t.Errorf("row %s: key ID %q, or the value in plain text", itemKey, keyID)
	}

	return keyID, sealed
}

func (s sealedRows) write(t *testing.T, itemKey, keyID string, sealed []byte) {
	t.Helper()

	const update = "UPDATE secret_values SET key_id=$1, value_sealed=$2 WHERE item_key=$3"

	_, err := s.database.ExecContext(t.Context(), update, keyID, sealed, itemKey)
	must(t, err)
}
