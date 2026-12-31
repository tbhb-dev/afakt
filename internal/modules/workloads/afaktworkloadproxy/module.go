// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktworkloadproxy is what the module workloads gives afakt-workload-proxy, the process that holds the
// connection of one boot of one workload's guest.
//
// The supervisor starts the process, and package handover says what it gives it. The proxy signs the guest in, and
// reads everything that the guest sends. It starts and watches the containers on the supervisor's orders, and gives
// each connection that a program of the workload makes its way. A request to api.github.com gets the workload's token.
// The proxy ends when the guest's connection or the supervisor's socket ends. On Linux and macOS it shuts itself in
// first, with the sandbox of its system.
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
	"net/netip"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/connections"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/githubapi"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxysandbox/host"
	"go.tbhb.dev/afakt/internal/platform/egress"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

const (
	// maxCalls is the most orders of the supervisor at once, with the stream of the messages.
	maxCalls = 144
	// dnsPort is where a name server listens.
	dnsPort = 53
	// lastLimit is how long the answers that are on their way to the supervisor may still take once the proxy ends.
	lastLimit = 2 * time.Second
)

var (
	errKey    = errors.New("the key of the guest's link can't be read")
	errModels = errors.New(
		"the module models isn't registered, so the workload has no certificate authority",
	)
	errSupervisor = errors.New("nothing serves the supervisor's orders")
)

// Deps is what a Module needs.
type Deps struct {
	// Handover has the supervisor's document.
	Handover io.Reader
	Log      *slog.Logger
	// Guest and Control are the guest's connection and the supervisor's socket. Nil means the descriptor that the
	// supervisor left.
	Guest, Control net.Conn
	// Outside connects to sites. Nil means the egress dialer with the policy and AllowPrivate targets.
	Outside connections.Dialer
	// Roots are the authorities of api.github.com. Nil means the system's.
	Roots *x509.CertPool
}

// Module is the workload proxy of one boot of one workload.
type Module struct {
	log            *slog.Logger
	guest, control net.Conn
	outside        connections.Dialer

	document handover.Document
	identity guestclient.Identity
	// brokered has the hosts that get a credential, each with what answers its requests.
	brokered map[string]http.Handler
	models   connections.Models
	// containers carries out the supervisor's orders, which supervisor serves.
	containers *Containers
	supervisor http.Handler
	// programs supplies connection reports in tests. Run uses the guest session.
	programs func(*guestclient.Session) connections.Programs
}

// New reads the supervisor's handover, and builds the proxy of that workload.
func New(deps Deps) (*Module, error) {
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
		log:      deps.Log,
		guest:    deps.Guest,
		control:  deps.Control,
		outside:  deps.Outside,
		document: document,
		identity: guestclient.Identity{Certificate: certificate, Guest: document.GuestCertificate},
		brokered: map[string]http.Handler{},
		models:   nil,
		programs: nil,

		containers: newContainers(),
		supervisor: nil,
	}

	if module.outside == nil {
		module.outside, err = sites(document)
		if err != nil {
			return nil, err
		}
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

// sites connects to sites with what the supervisor read on the host, so that the proxy needs nothing of the system
// once it's shut in.
func sites(document handover.Document) (*egress.Dialer, error) {
	own := func() ([]netip.Prefix, error) { return document.Networks, nil }
	config := egress.Config{
		Policy:   egress.NewPolicy(own, document.AllowPrivate...),
		Resolver: nil,
		Timeout:  0,
	}

	listed, err := host.NameServers(document.NameServers, document.Networks)
	if err != nil {
		return nil, err
	}

	if host.Sandboxed {
		servers := make([]netip.AddrPort, 0, len(listed))
		for _, server := range listed {
			servers = append(servers, netip.AddrPortFrom(server, dnsPort))
		}

		config.Resolver = egress.NewResolver(servers)
	}

	return egress.New(config), nil
}

// Run serves the supervisor's orders, signs the guest in, and then carries the connections of the workload's programs.
// It returns once the guest's connection or the supervisor's socket has ended, or ctx has. A proxy that takes its
// connections from the descriptors that the supervisor left shuts itself in before it reads from either one.
func (m *Module) Run(ctx context.Context) error {
	if m.models == nil {
		return errModels
	}

	if m.supervisor == nil {
		return errSupervisor
	}

	// Only a caller in the same process can give the connections, and its own process can't be shut in.
	inherited := m.guest == nil || m.control == nil

	err := m.inherit()
	if err != nil {
		return err
	}

	defer func() { _ = m.control.Close() }()

	if inherited {
		err = host.Apply(m.document.ServerSocket)
		if err != nil {
			return fmt.Errorf("shut the workload proxy in: %w", err)
		}
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	supervisor := serveOne(m.control, m.supervisor)
	defer supervisor.stop(context.WithoutCancel(ctx))

	// The last messages go out before the server stops, and after the guest's session has ended.
	defer m.containers.end()

	// In particular, the supervisor can die during the guest's TLS handshake.
	go func() {
		select {
		case <-supervisor.gone:
			m.containers.abandon()
			cancel()
		case <-ctx.Done():
		}
	}()

	session, err := guestclient.Connect(ctx, m.guest, m.identity)
	if err != nil {
		return fmt.Errorf("connect to the guest: %w", err)
	}

	defer func() { _ = session.Close() }()

	return m.serve(ctx, session)
}

// inherit takes the connections that the supervisor left, unless the caller gave them.
func (m *Module) inherit() error {
	var err error

	if m.guest == nil {
		m.guest, err = sockets.Inherited(handover.GuestDescriptor, "guest")
		if err != nil {
			return fmt.Errorf("the guest's connection: %w", err)
		}
	}

	if m.control == nil {
		m.control, err = sockets.Inherited(handover.ControlDescriptor, "supervisor")
		if err != nil {
			return fmt.Errorf("the supervisor's socket: %w", err)
		}
	}

	return nil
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

	m.containers.open(session, string(m.models.CertificatePEM()))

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

	var err error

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
