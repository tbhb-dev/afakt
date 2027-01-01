// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package supervisor starts the proxy of one boot, and has it start and watch the main container.
package supervisor

import (
	"cmp"
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyproc"
	"go.tbhb.dev/afakt/internal/platform/egress"
)

var (
	errStopped       = errors.New("the claimed instance has a stop")
	errGuestIdentity = errors.New("the boot has an incomplete guest identity")
	errGuestKey      = errors.New("encode the boot's private key")
	errSignedIn      = errors.New("the workload proxy did not report the guest's sign-in")
	errSilent        = errors.New("it said nothing in time")
)

// Supervisor starts the sibling proxy and gives it its orders.
type Supervisor struct {
	Proxy  string
	Stderr io.Writer
	// OutputDir holds stdout and stderr from the main container. Empty uses ".".
	//exhaustruct:optional
	OutputDir string
	// DrainLimit bounds the wait for output after the exit. Zero uses 5 s.
	//exhaustruct:optional
	DrainLimit time.Duration
	// SignInLimit bounds how long the guest has to sign in. Zero uses one minute.
	//exhaustruct:optional
	SignInLimit time.Duration
	// NameServers returns the host's name servers. Nil looks them up as the host is set.
	//exhaustruct:optional
	NameServers func(context.Context) []netip.AddrPort
	// LookEvery is how often the supervisor looks at them again. Zero uses 5 s.
	//exhaustruct:optional
	LookEvery time.Duration
	// Server gives the proxy the server. Without it, a boot with a worker's document makes one from that document,
	// and the proxy of another boot gets no server.
	//exhaustruct:optional
	Server *Server
}

// Supervise starts the proxy, and once that one is shut in, gets the values of
// the credentials to it. Only then does it have the machine boot. It owns the
// boot's listener. The provider owns the VM and stops it when the returned
// session ends or Supervise fails. The supervisor reads nothing from the guest:
// the proxy does, and sends its own messages.
//
//nolint:ireturn // The VM provider owns the boot session contract.
func (s Supervisor) Supervise(
	ctx context.Context,
	instance vmprovider.Boot,
) (vmprovider.Session, error) {
	s, err := s.withServer(instance)
	if err != nil {
		return nil, err
	}

	ctx, cancel := lifetime(ctx, instance.Receipt)

	booted, err := s.connect(ctx, instance)
	if err == nil {
		s.serve(ctx, booted)
		err = createAndStart(ctx, booted, instance)
	}

	if err != nil {
		cancel()

		if booted.orders != nil {
			booted.orders.close()
		}

		if booted.proxy != nil {
			err = booted.proxy.why(err)
			_ = booted.servers.Close()
		}

		return nil, err
	}

	session := &session{
		orders: booted.orders, proxy: booted.proxy, container: instance.Create.Name, cancel: cancel,
		ended: make(chan struct{}), outputDone: make(chan struct{}), err: nil,
		exited: make(chan struct{}),
	}

	go session.follow(ctx, booted.messages, cmp.Or(s.OutputDir, "."), follower{
		session: session, exited: instance.Exited, log: s.Stderr,
		limit: cmp.Or(s.DrainLimit, drainLimit), output: nil, closed: false, code: nil,
		reported: false, drain: nil,
	})

	if instance.Receipt.StdinContent != nil {
		go session.feed(ctx, instance.Input, s.Stderr)
	}

	go s.tellNameServers(ctx, booted.orders, booted.nameServers)

	return session, nil
}

// limitBackstop is what the session gets past the receipt's limit. The provider
// ends the workload at the limit: TERM, the grace period, KILL, and the save. The
// session is cut off only if that didn't happen.
const limitBackstop = workloads.DefaultTerminationGrace + vmprovider.SaveLimit +
	10*time.Second

func lifetime(
	ctx context.Context,
	receipt workloads.Receipt,
) (context.Context, context.CancelFunc) {
	deadline := receipt.Deadline
	if expires := receipt.ExpiresAt; !expires.IsZero() &&
		(deadline.IsZero() || expires.Before(deadline)) {
		deadline = expires
	}

	if !deadline.IsZero() {
		return context.WithDeadline(ctx, deadline.Add(limitBackstop))
	}

	return context.WithCancel(ctx)
}

// withServer is s with the way to the server of a boot whose worker gave the supervisor a document. It's made for each
// boot, because the token and the address are the document's.
func (s Supervisor) withServer(instance vmprovider.Boot) (Supervisor, error) {
	if s.Server != nil || instance.Access.Origin == "" {
		return s, nil
	}

	renewal, err := NewModelRenewal(instance.Access, instance.Receipt.LLMProfile != "")
	if err != nil {
		return s, fmt.Errorf("give the workload proxy the server: %w", err)
	}

	//nolint:forbidigo // The link paces its own tries, and limits each one.
	s.Server = &Server{Renewal: renewal, Dial: new(net.Dialer).DialContext}

	return s, nil
}

// booted is a proxy whose guest has signed in. Each field is there as far as the boot got.
type booted struct {
	proxy    *proxyProcess
	orders   *orders
	messages *inbox
	// environment is what the main container gets for its model and its credentials.
	environment containerEnvironment
	// nameServers are the ones that the handover has.
	nameServers []netip.AddrPort
	// servers is the socket that the sockets connected to the server go over.
	servers net.Conn
}

// serve gives the proxy of a boot the server, until the boot or the proxy ends.
func (s Supervisor) serve(ctx context.Context, proxy booted) {
	if s.Server == nil {
		_ = proxy.servers.Close() // The proxy gets no socket.

		return
	}

	ctx, cancel := context.WithCancel(ctx)

	go func() {
		<-proxy.proxy.done
		cancel()
	}()

	s.Server.serve(ctx, proxy.orders, proxy.messages, proxy.servers, s.Stderr)
}

func (s Supervisor) connect(ctx context.Context, instance vmprovider.Boot) (booted, error) {
	var made booted

	document, err := prepare(ctx, instance)
	if err != nil {
		return made, err
	}

	made.nameServers = s.nameServers(ctx)
	document.NameServers = made.nameServers

	// The proxy comes first: a sandbox that the system refuses fails the start before any machine boots.
	var guests *proxyproc.Guests

	made.proxy, guests, made.servers, err = startProxy(ctx, s.Proxy, s.Stderr, document)
	if err != nil {
		return made, err
	}

	// The port's passing closes it too, which does no harm.
	defer func() {
		if made.orders == nil {
			_ = guests.Close()
		}
	}()

	made.environment, err = giveValues(ctx, instance, made.proxy)
	if err != nil {
		return made, err
	}

	listener, err := instance.Machine(ctx)
	if err != nil {
		return made, fmt.Errorf("boot the virtual machine: %w", err)
	}

	return made, s.meet(ctx, &made, listener, guests)
}

// meet takes the guest's connection from the machine's port, passes it to the proxy over guests, and waits for the
// proxy to say that the guest has signed in.
func (s Supervisor) meet(
	ctx context.Context, made *booted, listener net.Listener, guests *proxyproc.Guests,
) error {
	// The port stays open until the guest has signed in.
	limit := cmp.Or(s.SignInLimit, signInLimit)

	port := openPort(ctx, listener, limit)
	defer port.close()

	late := time.After(limit + lastTry)

	first, err := port.accept()
	if err != nil {
		return noSignIn(port, err)
	}

	// port.pass takes first over, and closes it once the proxy has it.
	port.pass(first, guests)

	made.orders, err = openOrders(ctx, made.proxy.control)
	if err != nil {
		_ = made.proxy.control.Close()

		return err
	}

	made.messages, made.environment.certificate, err = signedIn(ctx, made.orders, late)
	if err != nil {
		// A proxy that says nothing anymore doesn't end with its socket.
		_ = made.proxy.process.Kill()

		return noSignIn(port, err)
	}

	return nil
}

// noSignIn says that the port's time is why no guest signed in, if it is.
func noSignIn(port *guestPort, err error) error {
	if errors.Is(port.why(), errNoSignIn) && !errors.Is(err, errNoSignIn) {
		return fmt.Errorf("%w: %w", errNoSignIn, err)
	}

	return err
}

// signedIn waits for the proxy's first message, which says that the guest has signed in. late ends the wait for a
// proxy that says nothing, also for one that never starts its answer.
func signedIn(
	ctx context.Context, proxy *orders, late <-chan time.Time,
) (*inbox, string, error) {
	received, err := proxy.messages(ctx, late)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %w", errSignedIn, err)
	}

	var (
		said workloads.ProxyMessage
		open bool
	)

	select {
	case said, open = <-received.messages:
	case <-late:
		return nil, "", fmt.Errorf("%w: %w", errSignedIn, errSilent)
	}

	switch {
	case !open:
		return nil, "", fmt.Errorf(
			"%w: %w",
			errSignedIn,
			errors.Join(context.Cause(ctx), received.err),
		)
	case said.Kind == workloads.ProxyDisconnected:
		return nil, "", fmt.Errorf(
			"%w: %w: %q", errSignedIn, vmprovider.ErrDisconnected, said.Problem,
		)
	case said.Kind != workloads.ProxySignedIn ||
		!x509.NewCertPool().AppendCertsFromPEM([]byte(said.Certificate)):
		return nil, "", fmt.Errorf("%w: %w", errSignedIn, errUnknown)
	}

	return received, said.Certificate, nil
}

func prepare(ctx context.Context, instance vmprovider.Boot) (handover.Document, error) {
	var none handover.Document

	if instance.Receipt.Stopped {
		return none, errStopped
	}

	err := ctx.Err()
	if err != nil {
		return none, fmt.Errorf("the claimed instance has ended: %w", err)
	}

	err = proxyproc.DisableCoreDumps()
	if err != nil {
		return none, fmt.Errorf("disable core dumps before reading credentials: %w", err)
	}

	return describe(instance)
}

// giveValues asks the server for the values of the instance's credentials, and passes them on to the proxy. It
// returns what the main container gets for them.
func giveValues(
	ctx context.Context, instance vmprovider.Boot, proxy *proxyProcess,
) (containerEnvironment, error) {
	var environment containerEnvironment

	answer, err := credentials(ctx, instance.Access, instance.InstanceID)
	if err != nil {
		return environment, err
	}

	environment.github = len(answer.brokered) != 0
	environment.placeholders = answer.env

	return environment, proxy.give(handover.Values{Credentials: answer.brokered})
}

func describe(instance vmprovider.Boot) (handover.Document, error) {
	var none handover.Document

	cert := instance.Identity.Certificate
	if len(cert.Certificate) == 0 {
		return none, errGuestIdentity
	}

	key, err := x509.MarshalPKCS8PrivateKey(cert.PrivateKey)
	if err != nil {
		return none, errGuestKey
	}

	defer clear(key)

	// The proxy is shut in before it could ask the system for these two.
	nameServers, err := proxyproc.NameServers()
	if err != nil {
		return none, err
	}

	networks, err := egress.HostNetworks()
	if err != nil {
		return none, err
	}

	return handover.Document{
		WorkloadID:         instance.ID,
		LLMProfile:         instance.Receipt.LLMProfile,
		ServerSocket:       instance.ServerSocket,
		HostCertificate:    cert.Certificate[0],
		HostKey:            handover.NewKey(key),
		AllowPrivate:       nil,
		NameServers:        nil,
		SandboxNameServers: nameServers,
		Networks:           networks,
		Inherited:          nil,
	}, nil
}

func createAndStart(ctx context.Context, proxy booted, instance vmprovider.Boot) error {
	create := container(instance, proxy.environment)

	// The container mounts the workspace, so the workspace gets its files first.
	err := hydrate(ctx, proxy.orders, instance, create)
	if err != nil {
		return err
	}

	err = proxy.orders.create(ctx, create)
	if err != nil {
		return fmt.Errorf("create the claimed instance's container: %w", err)
	}

	if instance.SignedIn != nil {
		instance.SignedIn()
	}

	if instance.Created != nil {
		err := instance.Created()
		if err != nil {
			return fmt.Errorf("record that the container was created: %w", err)
		}
	}

	if instance.OnAttach != nil && !instance.OnAttach() {
		return errStopped
	}

	err = proxy.orders.start(ctx)
	if err != nil {
		return fmt.Errorf("start the claimed instance's container: %w", err)
	}

	if instance.Ran != nil {
		instance.Ran()
	}

	return nil
}

func container(
	instance vmprovider.Boot, environment containerEnvironment,
) workloads.GuestContainer {
	create := instance.Create
	create.Hold, create.TTY, create.Stdin = false, false, instance.Receipt.StdinContent != nil
	environment.apply(&create, instance.Receipt.LLMProfile)

	return create
}
