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
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyproc"
	"go.tbhb.dev/afakt/internal/platform/serverlink"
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
	// Dial connects to the server. Zero uses [net.Dialer.DialContext].
	//exhaustruct:optional
	Dial func(ctx context.Context, network, address string) (net.Conn, error)
	// Connect starts HTTP/2 on the supervisor's connection to the server. Zero uses [serverlink.StartHTTP2].
	//exhaustruct:optional
	Connect serverlink.Connector
	// Clock is the computer's, unless a test sets its own.
	//exhaustruct:optional
	Clock serverlink.Clock
	// startProxyFn starts an in-process proxy in tests. Zero starts [Supervisor.Proxy].
	//exhaustruct:optional
	startProxyFn func(
		ctx context.Context, document handover.Document,
	) (*proxyProcess, net.Conn, net.Conn, error)
}

// Supervise owns the boot's listener. The provider owns the VM and stops it
// when the returned session ends or Supervise fails. The supervisor reads
// nothing from the guest: the proxy does, and sends its own messages.
//
//nolint:ireturn // The VM provider owns the boot session contract.
func (s Supervisor) Supervise(
	ctx context.Context,
	instance vmprovider.Boot,
) (vmprovider.Session, error) {
	defer func() { _ = instance.Guest.Close() }()

	ctx, cancel := lifetime(ctx, instance.Receipt)

	running, err := runIdentity(ctx, s, instance)
	if err != nil {
		cancel()

		return nil, err
	}

	booted, err := s.boot(ctx, cancel, running, instance)
	if err != nil {
		cancel()
		running.wait()

		return nil, err
	}

	session := &session{
		orders: booted.orders, proxy: booted.proxy, container: instance.Create.Name, cancel: cancel,
		ended: make(chan struct{}), outputDone: make(chan struct{}), err: nil,
		exited: make(chan struct{}), identity: running, cause: instance.Cause,
	}

	go session.follow(ctx, booted.messages, cmp.Or(s.OutputDir, "."), follower{
		session: session, exited: instance.Exited, log: s.Stderr,
		limit: cmp.Or(s.DrainLimit, drainLimit), output: nil, closed: false, code: nil,
		reported: false, drain: nil,
	})

	if instance.Receipt.StdinContent != nil {
		go session.feed(ctx, instance.Input, s.Stderr)
	}

	return session, nil
}

func (s Supervisor) dialer() func(ctx context.Context, network, address string) (net.Conn, error) {
	if s.Dial != nil {
		return s.Dial
	}

	//nolint:forbidigo // The renewal has its own limits and retries, as in serverlink/connect.go.
	dialer := new(net.Dialer)

	return dialer.DialContext
}

// boot starts the proxy, gives it the server, and starts the main container. If the
// identity ends before that finishes, boot kills the proxy, records the reason, and
// returns the identity's error.
func (s Supervisor) boot(
	ctx context.Context,
	cancel context.CancelFunc,
	running *runningIdentity,
	instance vmprovider.Boot,
) (booted, error) {
	bootDone := make(chan struct{})

	go func() {
		select {
		case <-running.ended():
			cancel()
		case <-bootDone:
		}
	}()

	booted, err := s.connect(ctx, instance)
	if err == nil {
		s.serve(ctx, booted, running.identity)
		err = createAndStart(ctx, booted, instance)
	}

	close(bootDone)

	if err == nil {
		return booted, nil
	}

	cancel()

	if booted.orders != nil {
		booted.orders.close()
	}

	if booted.proxy != nil {
		booted.proxy.kill()
		<-booted.proxy.done
		_ = booted.servers.Close()
	}

	select {
	case <-running.ended():
		reason, why := running.reason()
		recordEndCause(instance.Cause, reason, s.Stderr)

		return booted, why
	default:
		return booted, err
	}
}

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
		return context.WithDeadline(ctx, deadline)
	}

	return context.WithCancel(ctx)
}

// booted is a proxy whose guest has signed in. Each field is there as far as the boot got.
type booted struct {
	proxy    *proxyProcess
	orders   *orders
	messages *inbox
	// environment is what the main container gets for its model and its credentials.
	environment containerEnvironment
	// servers is the socket that the sockets connected to the server go over.
	servers net.Conn
}

// serve gives the proxy of a boot the server, until the boot or the proxy ends.
func (s Supervisor) serve(ctx context.Context, proxy booted, renewal Renewal) {
	if !proxyproc.PassesServerSockets() {
		_ = proxy.servers.Close() // Windows can't pass connected server sockets yet.

		return
	}

	ctx, cancel := context.WithCancel(ctx)

	go func() {
		<-proxy.proxy.done
		cancel()
	}()

	server := Server{
		Renewal: renewal,
		Dial:    s.dialer(),
		Clock:   cmp.Or[serverlink.Clock](s.Clock, serverlink.SystemClock{}),
	}
	server.serve(ctx, proxy.orders, proxy.messages, proxy.servers, s.Stderr)
}

func (s Supervisor) connect(ctx context.Context, instance vmprovider.Boot) (booted, error) {
	var made booted

	document, placeholders, err := prepare(ctx, instance)
	if err != nil {
		return made, err
	}

	defer clear(document.Credentials)

	made.environment.github = len(document.Credentials) != 0
	made.environment.placeholders = placeholders

	// The port stays open until the guest has signed in.
	limit := cmp.Or(s.SignInLimit, signInLimit)

	port := openPort(ctx, instance.Guest, limit)
	defer port.close()

	late := time.After(limit + lastTry)

	first, err := port.accept()
	if err != nil {
		return made, noSignIn(port, err)
	}

	// port.pass takes first over, and closes it once the proxy has it.
	passing := false
	defer func() {
		if !passing {
			_ = first.Close()
		}
	}()

	var guests net.Conn

	made.proxy, guests, made.servers, err = s.start(ctx, document)
	if err != nil {
		return made, err
	}

	passing = true

	port.pass(first, guests)

	made.orders, err = openOrders(ctx, made.proxy.control)
	if err != nil {
		_ = made.proxy.control.Close()

		return made, err
	}

	made.messages, made.environment.certificate, err = signedIn(ctx, made.orders, late)
	if err != nil {
		// A proxy that says nothing anymore doesn't end with its socket.
		made.proxy.kill()

		return made, noSignIn(port, err)
	}

	return made, nil
}

// start starts the proxy with its two sockets for passed connections, and returns the supervisor's ends of them: the
// one for the guest's connections, and the one for those to the server.
func (s Supervisor) start(
	ctx context.Context, document handover.Document,
) (*proxyProcess, net.Conn, net.Conn, error) {
	if s.startProxyFn != nil {
		return s.startProxyFn(ctx, document)
	}

	guests, child, err := proxyproc.SocketPair()
	if err != nil {
		return nil, nil, nil, err
	}

	servers, serversChild, err := proxyproc.SocketPair()
	if err != nil {
		_ = guests.Close()
		_ = child.Close()

		return nil, nil, nil, err
	}

	proxy, err := startProxy(ctx, s.Proxy, s.Stderr, child, serversChild, document)
	if err != nil {
		_ = guests.Close()
		_ = servers.Close()

		return nil, nil, nil, err
	}

	return proxy, guests, servers, nil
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

func prepare(ctx context.Context, instance vmprovider.Boot) (handover.Document, []string, error) {
	var none handover.Document

	if instance.Receipt.Stopped {
		return none, nil, errStopped
	}

	err := ctx.Err()
	if err != nil {
		return none, nil, fmt.Errorf("the claimed instance has ended: %w", err)
	}

	err = proxyproc.DisableCoreDumps()
	if err != nil {
		return none, nil, fmt.Errorf("disable core dumps before reading credentials: %w", err)
	}

	document, err := describe(instance)
	if err != nil {
		return none, nil, err
	}

	answer, err := credentials(ctx, instance.Access, instance.InstanceID)
	if err != nil {
		return none, nil, err
	}

	document.Credentials = answer.brokered

	return document, answer.env, nil
}

func describe(instance vmprovider.Boot) (handover.Document, error) {
	var none handover.Document

	cert := instance.Identity.Certificate
	if len(cert.Certificate) == 0 || len(instance.Identity.Guest) == 0 {
		return none, errGuestIdentity
	}

	key, err := x509.MarshalPKCS8PrivateKey(cert.PrivateKey)
	if err != nil {
		return none, errGuestKey
	}

	defer clear(key)

	return handover.Document{
		WorkloadID:       instance.ID,
		LLMProfile:       instance.Receipt.LLMProfile,
		ServerSocket:     instance.ServerSocket,
		HostCertificate:  cert.Certificate[0],
		HostKey:          handover.NewKey(key),
		GuestCertificate: instance.Identity.Guest,
		AllowPrivate:     nil,
		Credentials:      nil,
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
