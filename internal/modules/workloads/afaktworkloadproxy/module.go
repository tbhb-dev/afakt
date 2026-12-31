// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktworkloadproxy is what the module workloads gives afakt-workload-proxy, the process that holds the
// connection of one boot of one workload's guest.
//
// The supervisor starts the process, and package handover says what it gives it. The proxy signs the guest in, serves
// the guest API to the supervisor, and gives each connection that a program of the workload makes its way. A request
// to api.github.com gets the workload's token. The proxy ends when the guest's connection or the supervisor's socket
// ends.
package afaktworkloadproxy

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/connections"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/githubapi"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyinherit"
	"go.tbhb.dev/afakt/internal/platform/egress"
)

const (
	// maxCalls is the most calls of the supervisor at once, which is what a session with a guest takes.
	maxCalls = 144
	// lastLimit is how long the answers that are on their way to the supervisor may still take once the proxy ends.
	lastLimit = 2 * time.Second
)

var (
	errKey    = errors.New("the key of the guest's link can't be read")
	errModels = errors.New(
		"the module models isn't registered, so the workload has no certificate authority",
	)
)

// Deps is what a Module needs.
type Deps struct {
	// Handover has the supervisor's document, and Ready gets the proxy's one line.
	Handover io.Reader
	Ready    io.Writer
	Log      *slog.Logger
	// Guest and Control are the guest's connection and the supervisor's socket. Nil for both means what the
	// supervisor left.
	Guest, Control net.Conn
	// Outside connects to sites. Nil means the egress dialer with the policy and AllowPrivate targets.
	Outside connections.Dialer
	// Roots are the authorities of api.github.com. Nil means the system's.
	Roots *x509.CertPool
	// Shield keeps this process's memory out of crash reports. Nil means the system's way.
	Shield func() error
}

// Module is the workload proxy of one boot of one workload.
type Module struct {
	ready          io.Writer
	log            *slog.Logger
	guest, control net.Conn
	outside        connections.Dialer

	document handover.Document
	identity guestclient.Identity
	// brokered has the hosts that get a credential, each with what answers its requests.
	brokered map[string]http.Handler
	models   connections.Models
	// programs supplies connection reports in tests. Run uses the guest session.
	programs func(*guestclient.Session) connections.Programs
}

// New reads the supervisor's handover, and builds the proxy of that workload. The handover has the credentials, so
// New keeps the process's memory out of crash reports first, and reads nothing if that fails.
func New(deps Deps) (*Module, error) {
	shield := deps.Shield
	if shield == nil {
		shield = proxyinherit.DisableCoreDumps
	}

	err := shield()
	if err != nil {
		return nil, fmt.Errorf("keep the handover out of crash reports: %w", err)
	}

	document, err := handover.Decode(deps.Handover)
	if err != nil {
		return nil, err
	}

	key, err := x509.ParsePKCS8PrivateKey(document.HostKey.Reveal())
	if err != nil {
		return nil, errKey // The parser's error says nothing that helps, and it saw the key.
	}

	var certificate tls.Certificate

	certificate.Certificate, certificate.PrivateKey = [][]byte{document.HostCertificate}, key

	module := &Module{
		ready:    deps.Ready,
		log:      deps.Log,
		guest:    deps.Guest,
		control:  deps.Control,
		outside:  deps.Outside,
		document: document,
		identity: guestclient.Identity{Certificate: certificate, Guest: document.GuestCertificate},
		brokered: map[string]http.Handler{},
		models:   nil,
		programs: nil,
	}

	if module.outside == nil {
		module.outside = egress.New(egress.Config{
			Policy:   egress.NewPolicy(nil, document.AllowPrivate...),
			Resolver: nil,
			Timeout:  0,
		})
	}

	// The first github-token entry counts.
	for _, credential := range document.Credentials {
		if credential.Kind == workloads.GitHubTokenKind {
			module.brokered[githubapi.Host] = githubapi.New(githubapi.Config{
				Token:  credential.Token,
				Dialer: module.outside,
				Roots:  deps.Roots,
				Log:    deps.Log,
			})

			break
		}
	}

	return module, nil
}

// Run signs the guest in, serves the guest API to the supervisor, says that it's ready, and then carries the
// connections of the workload's programs. It returns once the guest's connection or the supervisor's socket has ended,
// or ctx has.
func (m *Module) Run(ctx context.Context) error {
	if m.models == nil {
		return errModels
	}

	err := m.inherit()
	if err != nil {
		return err
	}

	defer func() { _ = m.control.Close() }()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	ready := make(chan struct{})

	var relay http.Handler

	supervisor := serveOne(
		m.control,
		http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			select {
			case <-ready:
				relay.ServeHTTP(writer, request)
			case <-request.Context().Done():
			case <-ctx.Done():
			}
		}),
	)
	defer supervisor.stop(context.WithoutCancel(ctx))

	// In particular, the supervisor can die during the guest's TLS handshake.
	go func() {
		select {
		case <-supervisor.gone:
			cancel()
		case <-ctx.Done():
		}
	}()

	session, err := guestclient.Connect(ctx, m.guest, m.identity)
	if err != nil {
		return fmt.Errorf("connect to the guest: %w", err)
	}

	defer func() { _ = session.Close() }()

	relay = session.Relay()

	close(ready)

	return m.serve(ctx, session)
}

// inherit takes the connections that the supervisor left, unless the caller gave them.
func (m *Module) inherit() error {
	if m.guest != nil && m.control != nil {
		return nil
	}

	var err error

	m.guest, m.control, err = proxyinherit.Inherit(m.document.Inherited)

	return err
}

// serve does the proxy's work on the guest's session until one of the two connections ends.
func (m *Module) serve(ctx context.Context, session *guestclient.Session) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var links connections.Programs

	if m.programs != nil {
		links = m.programs(session)
	} else {
		reports, err := session.Connections(ctx)
		if err != nil {
			return fmt.Errorf("open the guest's connection reports: %w", err)
		}

		defer func() { _ = reports.Close() }()

		links = guestPrograms{session: session, reports: reports}
	}

	err := handover.Ready{Certificate: string(m.models.CertificatePEM())}.Encode(m.ready)
	if err != nil {
		return err
	}

	router := connections.New(connections.Config{
		Log: m.log, Proxy: m.models, ModelHosts: m.models.ModelHosts(), Brokered: m.brokeredHosts(),
		Outside: m.outside,
	})

	var carrying sync.WaitGroup

	const carriers = 2 // The model proxy, and the router of the connections.

	stopped := make(chan error, carriers)

	carrying.Go(func() { stopped <- m.models.Run(ctx) })
	carrying.Go(func() { stopped <- router.Run(ctx, links) })

	defer carrying.Wait()
	defer cancel()

	select {
	case <-ctx.Done():
	case <-session.Done():
	case err = <-stopped:
	}

	return outcome(session.Err(), err)
}

// outcome is what the proxy ends with, from why the guest's session ended and why the connections stopped. A guest
// that broke the protocol is a failure. One that went away is the end of the workload.
func outcome(session, connections error) error {
	switch {
	case errors.Is(session, guestclient.ErrViolation):
		return fmt.Errorf("the guest's session: %w", session)
	case errors.Is(session, guestclient.ErrSessionEnded):
		return nil
	default:
		return connections
	}
}

func (m *Module) brokeredHosts() []string {
	hosts := make([]string, 0, len(m.brokered))
	for host := range m.brokered {
		hosts = append(hosts, host)
	}

	return hosts
}
