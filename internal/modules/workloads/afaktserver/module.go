// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktserver is what afakt-server gets from the module of workloads: what takes
// the reports and claims of workers, and the tables of workloads.
package afaktserver

import (
	"context"
	"errors"
	"io/fs"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/secretgrants"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/store"
	"go.tbhb.dev/afakt/internal/platform/database"
)

var errIncomplete = errors.New(
	"workloads needs a database and its ID, the grants of secrets, and the server's version",
)

// Deps is what the module needs from the server.
type Deps struct {
	DB *database.Handle // bound to this module
	// DeploymentID names the database, apart from any other. The database's own
	// DeploymentID method is one.
	DeploymentID func(context.Context) (string, error)
	// Secrets gives out the tokens of workloads' credentials.
	Secrets secrets.WorkloadGrants
	// Version is the server's.
	Version string
}

// Module is the module of workloads in the server.
type Module struct {
	claims  app.Claims
	reports *app.ReportService
}

type deployments func(context.Context) (string, error)

func (d deployments) DeploymentID(ctx context.Context) (string, error) { return d(ctx) }

// New returns the module. The server makes the tables of [Migrations] before it calls
// the module.
func New(server Deps) (*Module, error) {
	if server.DB == nil || server.DeploymentID == nil || server.Secrets == nil ||
		server.Version == "" {
		return nil, errIncomplete
	}

	var deps app.Deps

	deps.Store = store.New(server.DB, deployments(server.DeploymentID))
	deps.CredentialTokens = secretgrants.New(server.Secrets)

	return &Module{
		claims:  app.NewClaims(deps),
		reports: app.NewReportService(deps, server.Version),
	}, nil
}

// Migrations returns the files that make the module's tables.
func Migrations() fs.FS { return store.Migrations() }

// Claims takes what a worker says and asks about the starts that it holds.
func (m *Module) Claims() app.Claims { return m.claims }

// Reports takes the reports of workers, and creates and stops the workloads that they
// run. No route of the server reaches it yet.
func (m *Module) Reports() *app.ReportService { return m.reports }
