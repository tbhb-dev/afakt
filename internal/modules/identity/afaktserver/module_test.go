// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/ownership"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
)

// noKeys stands for a secrets module on a computer without a store.
type noKeys struct{ secrets.ServerKeys }

func (noKeys) WriteServerKey(context.Context, string, secrets.Bytes) error {
	return secrets.ErrNoSecretStore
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
