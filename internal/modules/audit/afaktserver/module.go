// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktserver is what afakt-server gets from the module of the audit log:
// the tables of audit records, and the loggers of the modules' actions.
package afaktserver

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/audit/internal/store"
	"go.tbhb.dev/afakt/internal/platform/database"
)

var errIncomplete = errors.New("audit needs a database and the secret actions to claim")

// SecretActions declares the secret actions that the server claims on the audit registry.
type SecretActions struct {
	Created audit.Action
	Granted audit.Action
}

// Module is the module of the audit log in the server.
type Module struct {
	store    *store.Store
	registry *audit.Registry
	secrets  *audit.ActionLogger
	created  audit.Action
}

// New returns the module backed by handle, claiming actions on a new [audit.Registry].
// The server makes the tables of [Migrations] before writing records.
func New(handle *database.Handle, actions SecretActions) (*Module, error) {
	if handle == nil || actions.Created.Name == "" || actions.Created.Kind == "" ||
		actions.Granted.Name == "" || actions.Granted.Kind == "" {
		return nil, errIncomplete
	}

	records := store.New(handle)
	registry := audit.NewRegistry(records)

	logger, err := registry.Logger(actions.Created, actions.Granted)
	if err != nil {
		return nil, fmt.Errorf("claim secret audit actions: %w", err)
	}

	return &Module{
		store:    records,
		registry: registry,
		secrets:  logger,
		created:  actions.Created,
	}, nil
}

// Logger claims the actions of another module, and returns what logs them. It refuses
// an action that's claimed already.
func (m *Module) Logger(actions ...audit.Action) (*audit.ActionLogger, error) {
	logger, err := m.registry.Logger(actions...)
	if err != nil {
		return nil, fmt.Errorf("claim audit actions: %w", err)
	}

	return logger, nil
}

// Migrations returns the files that make the module's tables.
func Migrations() fs.FS { return store.Migrations() }

// AppendSecretAudit writes entry through the registry logger for secret actions.
func (m *Module) AppendSecretAudit(ctx context.Context, entry audit.Entry) error {
	return m.secrets.Log(ctx, entry.Record)
}

// HasSecretCreation reports whether the log has a creation entry for secretID.
func (m *Module) HasSecretCreation(ctx context.Context, secretID string) (bool, error) {
	return m.store.Has(ctx, m.created, secretID)
}
