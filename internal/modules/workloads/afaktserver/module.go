// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktserver provides workload use cases to the server.
package afaktserver

import (
	"context"
	"io/fs"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/store"
	"go.tbhb.dev/afakt/internal/platform/database"
)

// Migrations returns the workloads module's schema.
func Migrations() fs.FS { return store.Migrations() }

// Module is the server's access to one project's workloads.
type Module struct {
	store   *store.Store
	project string
}

// New connects the workloads module to the server's database.
func New(db *database.DB, project string) *Module {
	return &Module{store: store.New(db.For("workloads"), db), project: project}
}

// ListWorkloads lists saved workloads in this module's project.
func (m *Module) ListWorkloads(
	ctx context.Context,
	after string,
	limit int,
) (workloads.WorkloadPage, error) {
	return app.ListWorkloads(ctx, m.store, m.project, after, limit)
}
