// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktserver is what afakt-server gets from the module github: the receiver of
// GitHub's webhooks, on a listener of its own.
package afaktserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"

	"go.tbhb.dev/afakt/internal/modules/github"
	githubfaults "go.tbhb.dev/afakt/internal/modules/github/faults"
	adapter "go.tbhb.dev/afakt/internal/modules/github/internal/adapters/nats"
	"go.tbhb.dev/afakt/internal/modules/github/internal/adapters/webhook"
	security "go.tbhb.dev/afakt/internal/modules/github/internal/webhook"
	"go.tbhb.dev/afakt/internal/platform/config"
	"go.tbhb.dev/afakt/internal/platform/events/nats"
	"go.tbhb.dev/afakt/internal/platform/faults"
)

// streamTime is how long Start waits for the stream.
const streamTime = 5 * time.Second

// Deps is what the module needs from the program.
type Deps struct {
	Config github.Config
	Log    *slog.Logger
	Bus    nats.Bus
	// Permits says whether the program may listen on an address. Without a webhook
	// address, the module doesn't call it.
	Permits func(netip.Addr) bool
}

// Module is the module github in the server.
type Module struct {
	log     *slog.Logger
	bus     nats.Bus
	address string // Empty without a webhook address.
	handler http.HandlerFunc
	// listener is what Start opens for Run.
	listener net.Listener
}

// New refuses a webhook address that the program doesn't permit, and reads the secret.
func New(deps Deps) (*Module, error) {
	err := deps.Config.Validate()
	if err != nil {
		return nil, fmt.Errorf("github: %w", err)
	}

	address := deps.Config.WebhookListen()
	if address != "" {
		host, err := netip.ParseAddr(deps.Config.WebhookAddress)
		if err != nil || deps.Permits == nil || !deps.Permits(host) {
			return nil, fmt.Errorf("%w: github.webhook_address %q",
				config.ErrBind, deps.Config.WebhookAddress)
		}
	}

	key, err := security.ReadSecret(deps.Config.WebhookSecretFile)
	if err != nil {
		return nil, fmt.Errorf("github: %w", err)
	}

	bus := deps.Bus
	publish := func(ctx context.Context, got github.Webhook) error {
		return adapter.Publish(ctx, bus, got)
	}

	return &Module{
		log: deps.Log, bus: bus, address: address,
		handler: webhook.Receiver(deps.Log, key, publish), listener: nil,
	}, nil
}

// Start sets up the stream for external events, and opens the listener if there's a
// webhook address. A stream that can't be set up doesn't fail it, so that the rest of
// the program stays available.
func (m *Module) Start(ctx context.Context) error {
	m.setUpStream(ctx)

	if m.address == "" {
		return nil
	}

	listener, err := listenUnanswered(ctx, "tcp", m.address)
	if err != nil {
		return fmt.Errorf("listen on %s of github.webhook_address and github.webhook_port: %w",
			m.address, err)
	}

	m.listener = listener

	return nil
}

// Run receives webhooks on the listener of Start until ctx ends. Without a webhook
// address, it only waits for that.
func (m *Module) Run(ctx context.Context) error {
	if m.address == "" {
		<-ctx.Done()

		return nil
	}

	err := webhook.Serve(ctx, m.log, m.listener, m.handler)
	if err != nil {
		return fmt.Errorf("receive webhooks: %w", err)
	}

	return nil
}

func (m *Module) setUpStream(ctx context.Context) {
	limited, cancel := context.WithTimeout(ctx, streamTime)
	defer cancel()

	err := adapter.SetUp(limited, m.bus)
	if err == nil {
		return
	}

	const message = "the stream for external events isn't set up: webhooks may not become " +
		"events until you repair the cause and restart the server"

	m.log.ErrorContext(ctx, message, "error", err)
	faults.LogReporter{Log: m.log}.Report(ctx, faults.Report{
		Fault: faults.Declare(githubfaults.EventStreamUnavailable), Subject: adapter.Stream,
		State: faults.Unresolved, Since: time.Now(), Tries: 1, LastError: err.Error(),
		Source: "start the server",
	})
}

// listenUnanswered listens on address unless something answers there within a second.
// macOS lets a server listen on 127.0.0.1 beside a program that listens on all addresses,
// and then gives the server that program's requests.
//
//nolint:forbidigo // A probe of a local address, limited to one second.
func listenUnanswered(ctx context.Context, network, address string) (net.Listener, error) {
	dialer := new(net.Dialer)
	dialer.Timeout = time.Second

	conn, err := dialer.DialContext(ctx, network, address)
	if err == nil {
		err = fmt.Errorf("something answers there already: %w", syscall.EADDRINUSE)

		return nil, errors.Join(err, conn.Close())
	}

	return new(net.ListenConfig).Listen(ctx, network, address)
}
