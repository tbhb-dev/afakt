// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"bytes"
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

// SecretValues checks the encrypted store of secret values on a database without one.
// database is a second connection to it.
func SecretValues(t *testing.T, rows encrypted.Rows, database *sql.DB) {
	t.Helper()

	const hidden, value = "ALTER TABLE hidden_values RENAME TO secret_values", "made-up-value-9c4a"

	store := encrypted.New(rows, madeUpKey(t, "a"))

	secretstoretest.Run(t, func(*testing.T) secretstoretest.Fixture {
		// The store has no locked state.
		return secretstoretest.Fixture{Store: store, Lock: nil, Unlock: nil}
	})

	itemKey := secret.Key("sealed", "secret", 1)
	_, err := store.Put(t.Context(), itemKey, []byte(value))
	must(t, err)

	keyID, sealed, err := rows.ReadSecretValue(t.Context(), itemKey)
	must(t, err)

	if bytes.Contains(sealed, []byte(value)) || keyID == "" {
		t.Errorf("key ID %q, or the value in plain text", keyID)
	}

	got, err := encrypted.New(rows, madeUpKey(t, "b")).Get(t.Context(), itemKey)
	if got != nil || !errors.Is(err, secret.ErrSecretStoreDenied) {
		t.Errorf("another key: %d bytes, %v, want denied", len(got), err)
	}

	must(t, store.Delete(t.Context(), itemKey))

	// A database that answers and takes no write isn't ready for a sign-in. The check
	// itself leaves nothing.
	execute(t, database, "ALTER TABLE secret_values RENAME TO hidden_values")

	_, refused := store.Status(t.Context())

	execute(t, database, hidden)

	_, ready := store.Status(t.Context())
	left, err := rows.SecretValueIDs(t.Context())

	if !errors.Is(refused, secret.ErrSecretStoreUnavailable) || ready != nil || err != nil ||
		len(left) > 0 {
		t.Errorf("Status() = %v, then %v, and it left %q, %v", refused, ready, left, err)
	}
}
