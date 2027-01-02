// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package identity_test runs the modules of identity and of secrets together, as the
// server does, with the secret store that every system has: encrypted values in the
// database, under the key in a file. No test here reaches a keychain.
package identity_test

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-jose/go-jose/v4"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/identity"
	identityserver "go.tbhb.dev/afakt/internal/modules/identity/afaktserver"
	secretsserver "go.tbhb.dev/afakt/internal/modules/secrets/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/ownership"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
)

// auditLog stands in for the module audit. No server key has an entry.
type auditLog struct{}

func (auditLog) AppendSecretAudit(context.Context, audit.Entry) error { return nil }

func (auditLog) HasSecretCreation(context.Context, string) (bool, error) { return true, nil }

type held struct{}

func (held) Held(context.Context) error { return nil }

func (held) Release() error { return nil }

// keyFile writes a key for the encrypted store.
func keyFile(t *testing.T, fill string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "key")
	key := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte(fill), 32))

	err := os.WriteFile(path, []byte(key+"\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	return path
}

// server opens the database of a server, for one start of its program.
func server(t *testing.T, path string) *database.DB {
	t.Helper()

	pool, err := sqlite.Open(
		t.Context(), path, secretsserver.Migrations(), identityserver.Migrations(),
	)
	if err != nil || pool == nil {
		t.Fatal(err)

		return new(database.DB) // For the nil analyzer.
	}

	t.Cleanup(func() { _ = pool.Close() })

	return pool
}

// secretsModule starts the module of secrets, with its values under the key in the file.
func secretsModule(
	t *testing.T, pool *database.DB, key string, log *bytes.Buffer,
) *secretsserver.Module {
	t.Helper()

	module, err := secretsserver.New(secretsserver.Deps{
		DB: pool.For("secrets"), DeploymentID: pool.DeploymentID, Audit: auditLog{},
		Hold:    ownership.Hold{Lock: held{}, Path: "", Sole: true},
		KeyFile: key, Folder: t.TempDir(), Home: "",
		Log: slog.New(slog.NewTextHandler(log, nil)),
	})
	if err != nil || module == nil {
		t.Fatal(err)

		return new(secretsserver.Module) // For the nil analyzer.
	}

	err = module.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	return module
}

// start starts the two modules over one database, as a start of the server does, and
// returns the authority's certificate or why there's none.
func start(t *testing.T, path, key string, log *bytes.Buffer) (*x509.Certificate, error) {
	t.Helper()

	authority, err := started(t, path, key, log)
	if err != nil {
		return nil, err
	}

	bundle, err := authority.Issuer().Bundle()
	if err != nil || len(bundle.Authorities) != 1 {
		t.Fatal(err)
	}

	return bundle.Authorities[0], nil
}

// started is the module of identity after one start of the two.
func started(
	t *testing.T, path, key string, log *bytes.Buffer,
) (*identityserver.Module, error) {
	t.Helper()

	pool := server(t, path)

	authority, err := identityserver.New(identityserver.Deps{
		Config: identity.DefaultConfig(), DB: pool.For("identity"),
		DeploymentID: pool.DeploymentID,
		Keys:         secretsModule(t, pool, key, log).ForIdentity(),
		Hold:         ownership.Hold{Lock: held{}, Path: "", Sole: true},
		Log:          slog.New(slog.NewTextHandler(log, nil)),
	})
	if err != nil || authority == nil {
		t.Fatal(err)

		return nil, err // For the nil analyzer.
	}

	err = authority.Start(t.Context())
	if err != nil {
		return nil, errors.Join(err)
	}

	return authority, nil
}

// kept checks that a start has the authority of the first one.
func kept(t *testing.T, first *x509.Certificate, path, key string, log *bytes.Buffer) {
	t.Helper()

	again, err := start(t, path, key, log)
	if err != nil || again == nil || !again.Equal(first) {
		t.Fatal("another start:", err)
	}
}

// The server makes its authority once and keeps it over restarts, and another key file
// doesn't make another.
func TestAuthorityOverRestarts(t *testing.T) {
	t.Parallel()

	path, key, log := sqlitetest.Path(t), keyFile(t, "k"), &bytes.Buffer{}

	first, err := start(t, path, key, log)
	if err != nil || first == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	kept(t, first, path, key, log)

	_, err = start(t, path, keyFile(t, "x"), log)
	if !errors.Is(err, identity.ErrKeyBroken) {
		t.Error("with another key file:", err)
	}

	kept(t, first, path, key, log)

	if bytes.Contains(log.Bytes(), []byte("recovery incomplete")) ||
		bytes.Contains(log.Bytes(), []byte("PRIVATE KEY")) {
		t.Error("the log:", log)
	}
}

// A token from before a restart passes after it, because its key is in the store.
func TestTokenOverARestart(t *testing.T) {
	t.Parallel()

	path, key, log := sqlitetest.Path(t), keyFile(t, "k"), &bytes.Buffer{}

	first, err := started(t, path, key, log)
	if err != nil || first == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	token, err := first.Issuer().JoinToken(t.Context(), "t")
	if err != nil {
		t.Fatal(err)
	}

	again, err := started(t, path, key, log)
	if err != nil || again == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	checkSignature(t, again, token)

	if bytes.Contains(log.Bytes(), []byte("level=WARN")) ||
		bytes.Contains(log.Bytes(), []byte("PRIVATE KEY")) {
		t.Error("the log:", log)
	}
}

// checkSignature verifies a token against the keys that the authority gives out.
func checkSignature(t *testing.T, module *identityserver.Module, token identity.Token) {
	t.Helper()

	parsed, err := jose.ParseSignedCompact(
		string(token.Value.Reveal()), []jose.SignatureAlgorithm{jose.ES256},
	)
	if err != nil || parsed == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	keys, err := module.Issuer().TokenKeys(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	_, err = parsed.Verify(keys[parsed.Signatures[0].Protected.KeyID])
	if err != nil {
		t.Error("a token from before the restart:", err)
	}
}
