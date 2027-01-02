// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/audit/audittest"
	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/secretstest"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/ownership"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
)

// noKeys stands for a secrets module on a computer without a store.
type noKeys struct{ secrets.ServerKeys }

func (noKeys) WriteServerKey(context.Context, string, secrets.Bytes) error {
	return secrets.ErrNoSecretStore
}

// memoryKeys stands for a secrets module with a store.
type memoryKeys struct{ *secretstest.Fake }

func (k memoryKeys) WriteServerKey(ctx context.Context, name string, key secrets.Bytes) error {
	_, err := k.Put(ctx, name, key.Reveal())

	return err
}

func (k memoryKeys) ReadServerKey(ctx context.Context, name string) (secrets.Bytes, error) {
	value, err := k.Get(ctx, name)

	return secrets.NewBytes(value), err
}

func (k memoryKeys) DeleteServerKey(ctx context.Context, name string) error {
	return k.Delete(ctx, name)
}

func (k memoryKeys) ListServerKeys(ctx context.Context) ([]string, error) {
	return k.List(ctx, "")
}

type held struct{}

func (held) Held(context.Context) error { return nil }

func (held) Release() error { return nil }

// deps opens a new database, as cmd/ does, and returns what the module gets.
func deps(t *testing.T) afaktserver.Deps {
	t.Helper()

	var none afaktserver.Deps

	opened, err := sqlite.Open(t.Context(), sqlitetest.Path(t), afaktserver.Migrations())
	if err != nil || opened == nil {
		t.Fatal(err)

		return none // For the nil analyzer.
	}

	t.Cleanup(func() { _ = opened.Close() })

	return afaktserver.Deps{
		Config: identity.DefaultConfig(), DB: opened.For("identity"),
		DeploymentID: opened.DeploymentID, Keys: noKeys{ServerKeys: nil},
		Hold: ownership.Hold{Lock: held{}, Path: "", Sole: true},
		Log:  slog.New(slog.DiscardHandler),
	}
}

func TestStart(t *testing.T) {
	t.Parallel()

	module, err := afaktserver.New(deps(t))
	if err != nil || module == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	_, err = module.Issuer().Bundle()
	if !errors.Is(err, identity.ErrNotStarted) {
		t.Error("before Start:", err)
	}

	err = module.Start(t.Context())
	if !errors.Is(err, identity.ErrNoKeyStore) {
		t.Error("Start() without a store:", err)
	}
}

func TestNewRefuses(t *testing.T) {
	t.Parallel()

	var none afaktserver.Deps

	_, err := afaktserver.New(none)
	if err == nil {
		t.Error("New took nothing")
	}

	silent := deps(t)
	silent.Log = nil

	_, err = afaktserver.New(silent)
	if err == nil {
		t.Error("New took no log")
	}

	invalid := deps(t)
	invalid.Config.TrustDomain = "spiffe://prod.example.com"

	_, err = afaktserver.New(invalid)
	if !errors.Is(err, identity.ErrInvalid) {
		t.Error("a trust domain with a scheme:", err)
	}
}

// The use cases write to the module's tables, sign with its authority, and record in the
// log of their caller.
func TestSignIns(t *testing.T) {
	t.Parallel()

	given := deps(t)
	given.Keys = memoryKeys{Fake: secretstest.NewFake(0)}

	module, err := afaktserver.New(given)
	if err != nil || module == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	err = module.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	log := new(audittest.Logger)
	signIns := module.SignIns(log)

	token, signed, err := signIns.CreateToken(t.Context(), "uid:1")
	if err != nil || len(signed.Value.Reveal()) == 0 {
		t.Fatal(err)
	}

	// Another value of the use cases finds it in the module's tables.
	listed, err := module.SignIns(log).ListTokens(t.Context())
	if err != nil || len(listed) != 1 || listed[0].ID != token.ID {
		t.Errorf("ListTokens() = %+v, %v", listed, err)
	}

	holds(t, log.Records(), token.ID, signed)
}

// holds checks that the log has the one record of a creation, without the signed token.
func holds(t *testing.T, records []audit.Record, tokenID string, signed identity.Token) {
	t.Helper()

	if len(records) != 1 || records[0].Actor != "uid:1" || records[0].AFTokenID != tokenID {
		t.Errorf("records: %+v", records)
	}

	if strings.Contains(fmt.Sprintf("%+v", records), string(signed.Value.Reveal())) {
		t.Error("the record has the signed token")
	}
}
