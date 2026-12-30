// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store_test

import (
	"bytes"
	"database/sql"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/secretstore/encrypted"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/secretstore/secretstoretest"
)

// madeUpKey returns a key of 32 equal bytes, read from a file as a server reads it.
func madeUpKey(t *testing.T) encrypted.Key {
	t.Helper()

	const size, private = 32, 0o600

	path := filepath.Join(t.TempDir(), "key")
	text := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte("a"), size))
	must(t, os.WriteFile(path, []byte(text+"\n"), private))

	key, err := encrypted.ReadKey(path)
	must(t, err)

	return key
}

// secretValues checks the encrypted store of secret values on a database without one.
// database is a second connection to it.
func secretValues(t *testing.T, rows encrypted.Rows, database *sql.DB) {
	t.Helper()

	const hidden = "ALTER TABLE hidden_values RENAME TO secret_values"

	store := encrypted.New(rows, madeUpKey(t))

	secretstoretest.Run(t, func(*testing.T) secretstoretest.Fixture {
		// The store has no locked state.
		return secretstoretest.Fixture{Store: store, Lock: nil, Unlock: nil}
	})

	// A database that answers and takes no write isn't ready for a sign-in. The check
	// itself leaves nothing.
	execute(t, database, "ALTER TABLE secret_values RENAME TO hidden_values")

	_, refused := store.Status(t.Context())

	execute(t, database, hidden)

	_, ready := store.Status(t.Context())
	left, err := rows.SecretValueIDs(t.Context())

	if !errors.Is(refused, secrets.ErrSecretStoreUnavailable) || ready != nil || err != nil ||
		len(left) > 0 {
		t.Errorf("Status() = %v, then %v, and it left %q, %v", refused, ready, left, err)
	}
}
