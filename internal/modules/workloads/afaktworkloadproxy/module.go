// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktworkloadproxy is what the module workloads gives afakt-workload-proxy, the process that holds the
// connection of one boot of one workload's guest.
//
// The supervisor connects each socket to the server and passes it on, with the server's address, trust bundle, and the
// proxy's tokens. Package serverlink has the proxy's side of that.
//
// The supervisor starts the process, and package handover says what it gives it. On Linux and macOS the proxy shuts
// itself in first, with the sandbox of its system, and only then takes the values of the workload's credentials. It
// signs the guest in, and reads everything that the guest sends. It starts and watches the containers on the
// supervisor's orders, looks up the names of the workload's programs, and gives each connection that a program of the workload makes its way. A request to
// api.github.com gets the workload's token.
// When the guest's connection ends, the proxy says so and stays: only the supervisor knows why it ended, and ends the
// proxy. It ends by itself when the supervisor's socket does, or when it can't go on.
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
	"syscall"
	"time"

	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/connections"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/githubapi"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/lookups"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyinherit"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxysandbox/host"
	"go.tbhb.dev/afakt/internal/platform/egress"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
	"go.tbhb.dev/afakt/internal/platform/serverlink"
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
	errNotShutIn  = errors.New("the workload proxy isn't shut in yet")
	errLink       = errors.New("the workload proxy has no link to the server")
)

// Deps is what a Module needs.
type Deps struct {
	// Handover has the supervisor's document, and then the values of the credentials.
	Handover io.Reader
	// Ready gets [handover.Ready] once the proxy is shut in, and the supervisor waits for it before it sends the
	// values.
	Ready io.Writer
	Log   *slog.Logger
	// Guests gives the guest's connections, one for each Accept, and Control is the supervisor's socket. Nil for
	// both means what the supervisor left.
	Guests  net.Listener
	Control net.Conn
	// Link is the proxy's link to the server, which the supervisor's orders give what it needs.
	Link *serverlink.Link
	// Servers gives the sockets that are connected to the server. Nil means those that the supervisor passes on.
	Servers net.Listener
	// Outside connects to sites. Nil means the egress dialer with the policy and AllowPrivate targets.
	Outside connections.Dialer
	// Roots are the authorities of api.github.com. Nil means the system's.
	Roots *x509.CertPool
	// Shield keeps this process's memory out of crash reports. Nil means the system's way.
	Shield func() error
}

// Module is the workload proxy of one boot of one workload.
type Module struct {
	log *slog.Logger
	// checkPeer checks who listens on the server's socket. New makes it, because the sandbox refuses the call that
	// asks for this process's own user.
	checkPeer func(syscall.Conn) error
	guests    net.Listener
	control   net.Conn
	outside   connections.Dialer
	link      *serverlink.Link
	servers   net.Listener

	document handover.Document
	// handed has what the supervisor writes after the document, and ready is where the proxy asks for it.
	handed   handover.Reader
	ready    io.Writer
	roots    *x509.CertPool
	shutIn   bool
	identity guestclient.Identity
	// brokered has the hosts that get a credential, each with what answers its requests.
	brokered map[string]http.Handler
	models   connections.Models
	// containers carries out the supervisor's orders, which supervisor serves.
	containers *containers
	supervisor http.Handler
	// lookups has the names of the guest's programs, and their real addresses.
	lookups *lookups.Lookups
	// programs supplies connection reports in tests. Run uses the guest session.
	programs func(*guestclient.Session) connections.Programs
}

// New reads the supervisor's document, and builds the proxy of that workload. It has no credential yet:
// [Module.ShutIn] takes them. The handover has secrets, so New keeps the process's memory out of crash reports first,
// and reads nothing if that fails.
func New(deps Deps) (*Module, error) {
	shield := deps.Shield
	if shield == nil {
		shield = proxyinherit.DisableCoreDumps
	}

	err := shield()
	if err != nil {
		return nil, fmt.Errorf("keep the handover out of crash reports: %w", err)
	}

	handed := handover.NewReader(deps.Handover)

	document, err := handed.Document()
	if err != nil {
		return nil, err
	}

	document.ServerSocket = host.LinkPath(document.ServerSocket)

	key, err := x509.ParsePKCS8PrivateKey(document.HostKey.Reveal())
	if err != nil {
		return nil, errKey // The parser's error says nothing that helps, and it saw the key.
	}

	var certificate tls.Certificate

	certificate.Certificate, certificate.PrivateKey = [][]byte{document.HostCertificate}, key

	module := &Module{
		log:       deps.Log,
		checkPeer: sockets.PeerChecker(),
		guests:    deps.Guests,
		control:   deps.Control,
		outside:   deps.Outside,
		link:      deps.Link,
		servers:   deps.Servers,
		document:  document,
		handed:    handed,
		ready:     deps.Ready,
		roots:     deps.Roots,
		shutIn:    false,
		identity:  guestclient.Identity{Certificate: certificate},
		brokered:  map[string]http.Handler{},
		models:    nil,
		programs:  nil,

		containers: newContainers(),
		supervisor: nil,
		lookups:    nil,
	}

	own := func() ([]netip.Prefix, error) { return document.Networks, nil }
	policy := egress.NewPolicy(own, document.AllowPrivate...)
	module.lookups = lookups.New(lookups.Config{
		Servers: document.NameServers,
		Check:   checkAnswer(policy, document.AllowPrivate),
		Log:     deps.Log,
	})

	if module.outside == nil {
		module.outside = sites(policy, module.lookups)
	}

	return module, nil
}

// ShutIn takes the connections that the supervisor left, shuts the process in, says so, and then takes the values of
// the workload's credentials. Nothing has read from any of the connections by then. Call it once, before [Module.Hosts]
// and [Module.Run]. A caller in the same process can give both the guest's and the supervisor's connection, and then
// nothing shuts it in.
func (m *Module) ShutIn() error {
	err := m.take()
	if err != nil {
		return err
	}

	_, err = io.WriteString(m.ready, handover.Ready)
	if err != nil {
		return fmt.Errorf("tell the supervisor that the workload proxy is shut in: %w", err)
	}

	values, err := m.handed.Values()
	if err != nil {
		return fmt.Errorf("read the values of the credentials: %w", err)
	}

	// The first github-token entry counts.
	for _, credential := range values.Credentials {
		if credential.Kind == workloads.GitHubTokenKind {
			m.brokered[githubapi.Host] = githubapi.New(githubapi.Config{
				Token:  credential.Token,
				Dialer: m.outside,
				Roots:  m.roots,
				Log:    m.log,
			})

			break
		}
	}

	m.shutIn = true

	return nil
}

// sites connects to sites with what the supervisor read on the host, so that the proxy needs nothing of the system
// once it's shut in.
func sites(policy *egress.Policy, resolver *lookups.Lookups) *egress.Dialer {
	return egress.New(egress.Config{Policy: policy, Resolver: resolver, Timeout: 0})
}

// nameServers are those that the proxy asks, which its sandbox lets it reach.
func nameServers(document handover.Document) []netip.AddrPort {
	listed := host.NameServers(document.SandboxNameServers)
	servers := make([]netip.AddrPort, 0, len(listed))

	for _, server := range listed {
		servers = append(servers, netip.AddrPortFrom(server, dnsPort))
	}

	return servers
}

// checkAnswer checks an address of a name server's answer as a connection does. An answer has no port, so a
// private address that the workload may reach on one port passes, and the connection checks the port.
func checkAnswer(policy *egress.Policy, allowed []netip.AddrPort) func(netip.Addr) error {
	return func(address netip.Addr) error {
		for _, target := range allowed {
			if target.Addr() == address && policy.Check(target) == nil {
				return nil
			}
		}

		return policy.Check(netip.AddrPortFrom(address, 0))
	}
}

// Run serves the supervisor's orders, signs the guest in, and then carries the connections of the workload's programs.
// It returns once the supervisor's socket has ended, or ctx has, or with the error of a proxy that can't go on. It
// fails before [Module.ShutIn].
func (m *Module) Run(ctx context.Context) error {
	if m.models == nil {
		return errModels
	}

	if m.supervisor == nil {
		return errSupervisor
	}

	if !m.shutIn {
		return errNotShutIn
	}

	if m.link == nil {
		return errLink
	}

	defer func() { _ = m.control.Close() }()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	defer m.serveLink(ctx)()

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

	session, err := signIn(ctx, m.guests, m.identity)
	if err == nil {
		defer func() { _ = session.Close() }()

		err = m.serve(ctx, session)

		if _, gone := errors.AsType[*lossError](err); gone {
			_ = session.Close() // What still waits for the guest gets its answer.
		}
	} else {
		// The supervisor gets the reason in place of the sign-in.
		err = &lossError{why: fmt.Errorf("connect to the guest: %w", err), tell: true}
	}

	if gone, ok := errors.AsType[*lossError](err); ok {
		m.lose(ctx, gone)

		return nil
	}

	return err
}

// serveLink serves the link to the server on a goroutine of its own, so that a server that hangs holds nothing else
// back. It returns what ends it.
func (m *Module) serveLink(ctx context.Context) func() {
	if m.servers == nil {
		return func() {}
	}

	ctx, cancel := context.WithCancel(ctx)

	var linked sync.WaitGroup

	linked.Go(func() { m.link.Serve(ctx, m.servers) })

	return func() {
		cancel()
		linked.Wait()
	}
}

// lossError is the end of the guest's connection. It isn't a failure of the proxy.
type lossError struct {
	why  error
	tell bool // The supervisor gets why, too.
}

func (l *lossError) Error() string { return l.why.Error() }

// lose says that the guest's connection has ended, and waits for the supervisor to end the proxy.
func (m *Module) lose(ctx context.Context, gone *lossError) {
	if ctx.Err() != nil {
		return
	}

	m.log.LogAttrs(
		ctx,
		slog.LevelInfo,
		"the guest's connection ended",
		slog.Any("reason", gone.why),
	)

	problem := ""
	if gone.tell {
		problem = gone.why.Error()
	}

	m.containers.disconnected(ctx, problem)
	<-ctx.Done()
}

// loss is the end of a session whose guest has signed in, from the session and the reports of its connections. The
// supervisor gets the reason if the guest broke the protocol.
func loss(session, reports error) error {
	why := lossOf(session, reports)

	return &lossError{why: why, tell: errors.Is(why, guestclient.ErrViolation)}
}

// take has the connections ready, and shuts the process in if the supervisor left them: nothing has read from them yet.
// Only a caller in the same process can give the guest's and the supervisor's, and its own process can't be shut in.
func (m *Module) take() error {
	inherited := m.guests == nil || m.control == nil

	err := m.inherit()
	if err != nil || !inherited {
		return err
	}

	err = host.Apply(m.document.ServerSocket, nameServers(m.document), m.document.Networks)
	if err != nil {
		return fmt.Errorf("shut the workload proxy in: %w", err)
	}

	return nil
}

// inherit takes the connections that the supervisor left, unless the caller gave them.
func (m *Module) inherit() error {
	if m.guests != nil && m.control != nil {
		return nil
	}

	var err error

	m.guests, m.control, m.servers, err = proxyinherit.Inherit(m.document.Inherited)

	return err
}

// serve does the proxy's work on the guest's session. It returns a [*lossError] once the guest's connection has ended,
// another error if the proxy can't go on, and nil once ctx has ended.
func (m *Module) serve(ctx context.Context, session *guestclient.Session) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var links connections.Programs

	if m.programs != nil {
		links = m.programs(session)
	} else {
		reports, err := session.Connections(ctx)
		if err != nil {
			return loss(session.Err(), fmt.Errorf("open the guest's connection reports: %w", err))
		}

		defer func() { _ = reports.Close() }()

		links = guestPrograms{session: session, reports: reports}
	}

	// Before the containers, so that the first program's lookup finds it.
	queries, err := session.Lookups(ctx)
	if err != nil {
		return loss(session.Err(), fmt.Errorf("open the guest's name lookups: %w", err))
	}

	defer func() { _ = queries.Close() }()

	m.containers.open(session, string(m.models.CertificatePEM()))

	router := connections.New(connections.Config{
		Log: m.log, Proxy: m.models, ModelHosts: m.models.ModelHosts(), Brokered: m.brokeredHosts(),
		Outside: m.outside, Names: m.lookups,
	})

	var carrying sync.WaitGroup

	served, routed, looked := make(chan error, 1), make(chan error, 1), make(chan error, 1)

	carrying.Go(func() { served <- m.models.Run(ctx) })
	carrying.Go(func() { routed <- router.Run(ctx, links) })
	carrying.Go(func() { looked <- m.lookups.Serve(ctx, queries) })

	defer carrying.Wait()
	defer cancel()

	select {
	case <-ctx.Done():
		return nil
	case <-session.Done():
		return loss(session.Err(), nil)
	case err := <-routed: // The guest reports no more connections.
		return loss(session.Err(), err)
	case err := <-looked: // The guest sends no more lookups.
		return loss(session.Err(), err)
	case err := <-served:
		return err
	}
}

// lossOf is why the guest's connection ended, from the session and from the reports of its connections. The one that
// says that the guest broke the protocol counts.
func lossOf(session, reports error) error {
	switch {
	case errors.Is(session, guestclient.ErrViolation):
		return session
	case errors.Is(reports, guestclient.ErrViolation):
		return reports
	case session != nil:
		return session
	case reports != nil:
		return reports
	default:
		return guestclient.ErrSessionEnded
	}
}

func (m *Module) brokeredHosts() []string {
	hosts := make([]string, 0, len(m.brokered))
	for host := range m.brokered {
		hosts = append(hosts, host)
	}

	return hosts
}
