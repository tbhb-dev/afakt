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

var errIncomplete = errors.New("audit needs a database")

// Module is the module of the audit log in the server.
type Module struct {
	store    *store.Store
	registry *audit.Registry
}

// New returns the module backed by handle. The server makes the tables of [Migrations]
// before writing records.
func New(handle *database.Handle) (*Module, error) {
	if handle == nil {
		return nil, errIncomplete
	}

	records := store.New(handle)

	return &Module{store: records, registry: audit.NewRegistry(records)}, nil
}

// Logger claims the actions of a module, and returns what logs them. It refuses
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

// Has reports whether the log has a record of the action about subjectID, as
// [audit.Reader] says.
func (m *Module) Has(ctx context.Context, action audit.Action, subjectID string) (bool, error) {
	return m.store.Has(ctx, action, subjectID)
}
