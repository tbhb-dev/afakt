// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktserver is what afakt-server gets from the module of models: the gateway
// that answers the model requests of workloads, and the tables of LLM profiles.
package afaktserver

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"time"

	"go.tbhb.dev/afakt/internal/modules/faults"
	"go.tbhb.dev/afakt/internal/modules/models/internal/adapters/llmupstream"
	"go.tbhb.dev/afakt/internal/modules/models/internal/app"
	"go.tbhb.dev/afakt/internal/modules/models/internal/store"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/egress"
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
	// Provider, if not nil, replaces the way to the model provider, which only a test
	// does.
	Provider *Provider //exhaustruct:optional
}

// Provider is a way to a model provider: how to connect, and which certificates to
// trust.
type Provider = llmupstream.Options

// Module is the module of models in the server.
type Module struct {
	profiles *app.Service
	gateway  *app.Gateway
}

// New returns the module. The server makes the tables of [Migrations] before the first
// model request.
func New(deps Deps) (*Module, error) {
	if deps.DB == nil || deps.Secrets == nil || deps.ProjectID == "" || deps.Log == nil {
		return nil, errIncomplete
	}

	upstream := deps.Provider
	if upstream == nil {
		upstream = new(provider())
	}

	profiles := app.New(store.New(deps.DB), deps.Secrets, deps.Secrets)
	forwarder := app.NewForwarder(llmupstream.New(*upstream), deps.Log,
		app.Timeout(faults.LogReporter{Log: deps.Log}, time.Now))

	gateway := app.NewGateway(profiles, forwarder, deps.ProjectID, deps.Secrets.Refresh)

	return &Module{profiles, gateway}, nil
}

// Migrations returns the files that make the module's tables.
func Migrations() fs.FS { return store.Migrations() }

// provider connects to public addresses alone, as a workload's own egress does.
func provider() llmupstream.Options {
	var policy egress.Config // Its zero value is the strictest.

	return llmupstream.Strict(egress.New(policy).Dial)
}
