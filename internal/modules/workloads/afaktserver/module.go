// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktserver is what afakt-server gets from the module of workloads: what the
// handlers of the workloads and worker APIs call, and the tables of workloads.
//
// The server registers the worker's routes on the worker API and those of workloads on
// the API socket, with a [Module] in the Deps of each handler.
package afaktserver

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib"
	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	contentnats "go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/nats"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/secretgrants"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/store"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/events/nats"
)

var errIncomplete = errors.New(
	"workloads needs a database and its ID, the grants of secrets, a content store, " +
		"a check of image signatures, a folder for the image cache, " +
		"the server's project and version, an audit log, and a log",
)

// ContentStore is the object store that holds the bytes of inputs and output.
type ContentStore = app.ContentStore

// Deps is what the module needs from the server.
type Deps struct {
	DB *database.Handle // bound to this module
	// DeploymentID names the database, apart from any other. The database's own
	// DeploymentID method is one.
	DeploymentID func(context.Context) (string, error)
	// Secrets gives out the tokens of workloads' credentials.
	Secrets secrets.WorkloadGrants
	// Content holds the bytes of the inputs and the output of instances.
	Content ContentStore
	// Signatures checks who signed afakt's private image, which CacheDir keeps.
	Signatures afaktdistrib.ImageSignatures
	CacheDir   string
	// Registry reaches the registry of that image. Nil is the default one.
	Registry http.RoundTripper
	// Project is the ID of the server's project.
	Project string
	// Version is the server's.
	Version string
	// Audit takes the records of the actions of the actions package.
	Audit audit.Logger
	// Now is the clock of worker tokens and joins. Nil means [time.Now].
	//exhaustruct:optional
	Now func() time.Time
	Log *slog.Logger
	// ReportWait, which only a test sets, ends a report's wait for news this long
	// after its save, and so before the hold does. Zero leaves the hold.
	//exhaustruct:optional
	ReportWait time.Duration
}

// Module is the module of workloads in the server.
type Module struct {
	deps    app.Deps
	claims  app.Claims
	reports *app.ReportService
	records app.WorkloadReader
	lister  app.WorkloadLister
	content *app.ContentService
	images  *app.SignedImages
	workers *app.Directory
	joins   *app.AuditedJoins
	project string
	log     *slog.Logger
	// requests are those that are open for instances.
	requests *app.InstanceRequests
	// stopped closes when [Module.Run] ends, and stop closes it.
	stopped chan struct{}
	stop    func()
	// reportWait is [Deps.ReportWait].
	reportWait time.Duration
}

type deployments func(context.Context) (string, error)

func (d deployments) DeploymentID(ctx context.Context) (string, error) { return d(ctx) }

// complete says whether the server has given everything that the module needs.
func (d Deps) complete() bool {
	return d.DB != nil && d.DeploymentID != nil && d.Secrets != nil && d.Content != nil &&
		d.Signatures != nil && d.CacheDir != "" &&
		d.Project != "" && d.Version != "" && d.Audit != nil && d.Log != nil
}

// New returns the module. The server makes the tables of [Migrations] before it calls
// the module.
func New(server Deps) (*Module, error) {
	if !server.complete() {
		return nil, errIncomplete
	}

	var deps app.Deps

	requests := app.NewInstanceRequests()
	saved := store.New(server.DB, deployments(server.DeploymentID), requests)
	deps.Store = saved
	deps.CredentialTokens = secretgrants.New(server.Secrets)
	deps.Content = server.Content
	deps.Audit = server.Audit

	now := server.Now
	if now == nil {
		now = time.Now
	}

	stopped := make(chan struct{})
	reports := app.NewReportService(deps, server.Version)

	return &Module{
		deps:     deps,
		claims:   app.NewClaims(deps),
		reports:  reports,
		workers:  app.NewDirectory(deps, server.Version, reports),
		joins:    app.NewAuditedJoins(saved, now, server.Audit),
		records:  app.NewWorkloadReader(deps),
		lister:   saved,
		content:  app.NewContentService(deps, server.Project, time.Now),
		images:   signedImages(server, server.Log),
		project:  server.Project,
		log:      server.Log,
		requests: requests,
		stopped:  stopped,
		stop:     sync.OnceFunc(func() { close(stopped) }),

		reportWait: server.ReportWait,
	}, nil
}

// NewWithContent opens the server's output store and builds the module. It fails if
// the bucket of the output can't be set up.
func NewWithContent(ctx context.Context, bus nats.Bus, server Deps) (*Module, error) {
	content, err := contentnats.Open(ctx, bus)
	if err != nil {
		return nil, fmt.Errorf("open the workload output store: %w", err)
	}

	server.Content = content

	return New(server)
}

// Migrations returns the files that make the module's tables.
func Migrations() fs.FS { return store.Migrations() }

// Claims is what the handler of the workload API calls.
func (m *Module) Claims() app.Claims { return m.claims }

// Reports takes the reports of workers, and creates and stops the workloads that
// they run.
func (m *Module) Reports() *app.ReportService { return m.reports }

// Directory answers what people ask about workers. Only a server that holds the
// lock on its database may call it.
func (m *Module) Directory() *app.Directory { return m.workers }

// Joins makes worker tokens and lets workers join with them. Only a server that holds
// the lock on its database may call it.
func (m *Module) Joins() *app.AuditedJoins { return m.joins }

// RemoveWorker is the directory's Remove on behalf of actor, whom the audit record
// names.
func (m *Module) RemoveWorker(
	ctx context.Context, actor, ref, id string, revision uint64, force bool,
) (workloads.Removal, error) {
	return m.workers.As(actor).Remove(ctx, ref, id, revision, force)
}

// Run takes back reservations of silent workers and deletes content that nothing
// refers to, until ctx ends. It then ends the wait of every open report, and every
// pull of the private image.
func (m *Module) Run(ctx context.Context) error {
	watched := app.Watch(ctx, m.log, m.deps)
	defer watched()
	defer m.images.Close()

	// The server holds the lock of its database, so it alone sweeps.
	swept := m.content.Start(ctx, m.log, true)
	defer swept()

	<-ctx.Done()
	m.stop()

	return nil
}
