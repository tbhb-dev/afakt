// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktserver is what afakt-server gets from the module of models: the gateway
// that answers the model requests of local workloads, and the tables of LLM profiles.
package afaktserver

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"time"

	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/models/internal/adapters/llmupstream"
	"go.tbhb.dev/afakt/internal/modules/models/internal/app"
	"go.tbhb.dev/afakt/internal/modules/models/internal/store"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/egress"
	"go.tbhb.dev/afakt/internal/platform/faults"
)

var errIncomplete = errors.New("models needs a database, secrets, a project, and a log")

// Deps is what the module needs from the server.
type Deps struct {
	DB *database.Handle // bound to this module
	// Secrets says what state and version a profile's secret has, hands out its value,
	// and renews a sign-in only if that version is still current and due.
	Secrets interface {
		app.SecretReader
		app.SecretGranter
		Refresh(ctx context.Context, secretID string, version uint64) error
	}
	// ProjectID is the project whose profiles answer model requests.
	ProjectID string
	Log       *slog.Logger
	// Dial and Roots override how the module connects to model providers when non-nil.
	// Nil uses the strict public-address dialer and the system roots.
	Dial  func(context.Context, string, string) (net.Conn, error) //exhaustruct:optional
	Roots *x509.CertPool                                          //exhaustruct:optional
}

// Module is the module of models in the server.
type Module struct {
	profiles *app.Service
	gateway  *app.Gateway
}

// New returns the module. The server makes the tables of [Migrations] before the first
// model request.
func New(deps Deps) (*Module, error) {
	upstream := provider()
	if deps.Dial != nil {
		upstream.Dial = deps.Dial
	}

	if deps.Roots != nil {
		upstream.Roots = deps.Roots
	}

	return build(deps, upstream)
}

// Migrations returns the files that make the module's tables.
func Migrations() fs.FS { return store.Migrations() }

// CreateProfile validates and stores an LLM profile through the module's service.
func (m *Module) CreateProfile(
	ctx context.Context, projectID, provider, name, secretID string,
) (models.View, error) {
	view, err := m.profiles.Create(ctx, projectID, provider, name, secretID)
	if err != nil {
		return models.View{}, fmt.Errorf("create LLM profile: %w", err)
	}

	return view, nil
}

// build is New with the way to the model provider, which a test replaces.
func build(deps Deps, upstream llmupstream.Options) (*Module, error) {
	if deps.DB == nil || deps.Secrets == nil || deps.ProjectID == "" || deps.Log == nil {
		return nil, errIncomplete
	}

	profiles := app.New(store.New(deps.DB), deps.Secrets, deps.Secrets)
	forwarder := app.NewForwarder(llmupstream.New(upstream), deps.Log,
		app.Timeout(faults.LogReporter{Log: deps.Log}, time.Now))

	return &Module{
		profiles: profiles,
		gateway:  app.NewGateway(profiles, forwarder, deps.ProjectID, deps.Secrets.Refresh),
	}, nil
}

// provider connects to public addresses alone, as a workload's own egress does.
func provider() llmupstream.Options {
	var policy egress.Config // Its zero value is the strictest.

	return llmupstream.Strict(egress.New(policy).Dial)
}
