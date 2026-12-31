// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktworkloadproxy is what a workload's proxy gets from the module of models:
// the model proxy of one workload, with its certificate authority, the endpoint of
// llm.afakt.internal, and the client of the server's socket.
package afaktworkloadproxy

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"slices"

	"go.tbhb.dev/afakt/internal/modules/faults"
	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/models/internal/adapters/llmlink"
	"go.tbhb.dev/afakt/internal/modules/models/internal/adapters/llmproxy"
	"go.tbhb.dev/afakt/internal/platform/egress"
)

var errIncomplete = errors.New("the model proxy needs a log, a workload, and the server")

// Deps is what the module needs from the workload's proxy.
type Deps struct {
	Log *slog.Logger
	// WorkloadID names the workload in each model request.
	WorkloadID string
	// Profile is the workload's LLM profile, as PROVIDER:NAME, or empty without one.
	Profile string
	// Server opens a connection to the server's socket for model requests. Whoever
	// passes it in checks who listens there.
	Server func(context.Context) (net.Conn, error)
	// Hosts are the names that the proxy answers besides llm.afakt.internal, each with
	// what answers its requests. The certificate authority signs these names too.
	Hosts map[string]http.Handler
}

// Module is the model proxy of one workload.
type Module struct {
	proxy       *llmproxy.Proxy
	certificate []byte
	hosts       []string
}

// New returns the proxy, with a certificate authority of its own. It opens no file and no
// connection.
func New(deps Deps) (*Module, error) {
	if deps.Log == nil || deps.WorkloadID == "" || deps.Server == nil {
		return nil, errIncomplete
	}

	var (
		link       llmproxy.Link
		tokenHosts []string
		modelHosts []string
	)

	if deps.Profile != "" {
		profile, err := models.ParseRef(deps.Profile)
		if err != nil {
			return nil, fmt.Errorf("read the workload's LLM profile: %w", err)
		}

		// agy asks Google for tokens, and the proxy answers in Google's place.
		if profile.Provider == models.Agy {
			tokenHosts = []string{egress.AgyOAuthHost}
		}

		link = llmlink.New(llmlink.Logged(deps.Log, deps.Server), deps.WorkloadID, deps.Profile,
			llmlink.Timeout(faults.LogReporter{Log: deps.Log}))

		modelHosts = append([]string{egress.ModelName}, tokenHosts...)
	}

	proxy, certificate, err := llmproxy.Open(link, deps.Hosts, tokenHosts...)
	if err != nil {
		return nil, fmt.Errorf("open the model proxy: %w", err)
	}

	return &Module{proxy, certificate, modelHosts}, nil
}

// ConnectServer starts HTTP/2 on a connection to the server whose handshake is done and checked. The proxy's link to
// the server takes it.
func ConnectServer(ctx context.Context, conn *tls.Conn) (*http.ClientConn, error) {
	made, err := llmlink.Connect(ctx, conn)
	if err != nil {
		return nil, fmt.Errorf("connect the model link: %w", err)
	}

	return made, nil
}

// CertificatePEM returns the certificate of the authority, which the workload has to
// trust.
func (m *Module) CertificatePEM() []byte { return m.certificate }

// ModelHosts returns the names that the proxy answers, apart from those of Deps.Hosts:
// llm.afakt.internal, and each provider's host whose place it takes.
func (m *Module) ModelHosts() []string { return slices.Clone(m.hosts) }

// Dial opens a connection to the proxy, for a connection of the workload to a name that the
// proxy answers, on port 443. It waits for [Module.Run] or until ctx ends.
func (m *Module) Dial(ctx context.Context, name string, port uint16) (interface {
	net.Conn
	CloseWrite() error
}, error,
) {
	return m.proxy.Dial(ctx, name, port)
}

// Run serves the workload's connections until ctx ends, and returns once every connection
// and request is done. Call it once.
func (m *Module) Run(ctx context.Context) error {
	m.proxy.Run(ctx)

	return nil
}
