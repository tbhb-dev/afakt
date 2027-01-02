// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktserver is what afakt-server gets from the module of identity: the
// authority that issues certificates and tokens, the sign-ins of af, and the module's
// tables.
package afaktserver

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"time"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/adapters/pki"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/app"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/store"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/ownership"
)

var errIncomplete = errors.New(
	"identity needs a database and its ID, a place for its keys, the server's lock, and a log",
)

// Deps is what the module needs from the server.
type Deps struct {
	Config identity.Config
	DB     *database.Handle // bound to this module
	// DeploymentID names the database, apart from any other. The database's own
	// DeploymentID method is one.
	DeploymentID func(context.Context) (string, error)
	// Keys is where the authority's key goes. secrets has it.
	Keys secrets.ServerKeys
	// Hold is what the server holds of its database.
	Hold ownership.Hold
	// Log gets the module's warnings.
	Log *slog.Logger
	// Now is the clock of certificates and tokens. Nil means [time.Now].
	//exhaustruct:optional
	Now func() time.Time
}

// Module is the module of identity in the server.
type Module struct {
	records *store.Store
	issuer  *app.Issuer
}

// New returns the module. It refuses a configuration that can't be one. The server makes
// the tables of [Migrations] before [Module.Start].
func New(deps Deps) (*Module, error) {
	if deps.DB == nil || deps.DeploymentID == nil || deps.Keys == nil ||
		deps.Hold.Lock == nil || deps.Log == nil {
		return nil, errIncomplete
	}

	err := deps.Config.Validate()
	if err != nil {
		return nil, fmt.Errorf("set up identity: %w", err)
	}

	now := deps.Now
	if now == nil {
		now = time.Now
	}

	records := store.New(deps.DB)

	return &Module{records: records, issuer: app.New(app.Deps{
		Records: records, Keys: deps.Keys, PKI: pki.PKI{}, Lock: deps.Hold.Lock,
		DeploymentID: deps.DeploymentID, TrustDomain: deps.Config.TrustDomain, Now: now,
		Log: deps.Log,
	})}, nil
}

// Migrations returns the files that make the module's tables.
func Migrations() fs.FS { return store.Migrations() }

// Start reads the server's authority, or makes it. The module that keeps the key has to
// have started.
func (m *Module) Start(ctx context.Context) error {
	err := m.issuer.Start(ctx)
	if err != nil {
		return fmt.Errorf("start identity: %w", err)
	}

	return nil
}

// Issuer returns what issues and checks identities. It works from Start on.
func (m *Module) Issuer() *app.Issuer { return m.issuer }

// SignIns returns the use cases of af's sign-in tokens and sign-ins, which record each
// change in log. Listing and deleting also work without [Module.Start], and creating a
// token doesn't.
func (m *Module) SignIns(log audit.Logger) *app.AFSignIns {
	return app.NewAFSignIns(m.records, m.issuer, log)
}
