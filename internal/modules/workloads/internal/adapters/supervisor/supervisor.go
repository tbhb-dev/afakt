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
	"os"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyproc"
)

var (
	errStopped       = errors.New("the claimed start has a stop")
	errNoCommand     = errors.New("the claimed start has no command")
	errGuestIdentity = errors.New("the boot has an incomplete guest identity")
	errGuestKey      = errors.New("encode the boot's private key")
	errSignedIn      = errors.New("the workload proxy did not report the guest's sign-in")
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
}

// Supervise owns the boot's listener. The provider owns the VM and stops it
// when the returned session ends or Supervise fails. The supervisor reads
// nothing from the guest: the proxy does, and sends its own messages.
//
//nolint:ireturn // The VM provider owns the boot session contract.
func (s Supervisor) Supervise(
	ctx context.Context,
	start vmprovider.Boot,
) (vmprovider.Session, error) {
	defer func() { _ = start.Guest.Close() }()

	ctx, cancel := lifetime(ctx, start.Receipt)

	booted, err := s.connect(ctx, start)
	if err == nil {
		err = createAndStart(ctx, booted, start)
	}

	if err != nil {
		cancel()

		if booted.orders != nil {
			booted.orders.close()
		}

		if booted.proxy != nil {
			<-booted.proxy.done
		}

		return nil, err
	}

	session := &session{
		orders: booted.orders, proxy: booted.proxy, container: start.Create.Name, cancel: cancel,
		ended: make(chan struct{}), outputDone: make(chan struct{}), err: nil,
	}

	go session.follow(ctx, booted.messages, cmp.Or(s.OutputDir, "."), follower{
		session: session, exited: start.Exited, log: s.Stderr,
		limit: cmp.Or(s.DrainLimit, drainLimit), output: nil, closed: false, code: nil,
		reported: false, drain: nil,
	})

	return session, nil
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
	// certificate is the workload's authority, which the main container has to trust.
	certificate string
	github      bool
}

func (s Supervisor) connect(ctx context.Context, start vmprovider.Boot) (booted, error) {
	var made booted

	document, err := prepare(ctx, start)
	if err != nil {
		return made, err
	}

	defer clear(document.Credentials)

	made.github = len(document.Credentials) != 0

	conn, err := acceptFile(ctx, start.Guest)
	if err != nil {
		return made, err
	}

	defer func() { _ = conn.Close() }()

	made.proxy, err = startProxy(ctx, s.Proxy, s.Stderr, conn, document)
	if err != nil {
		return made, err
	}

	made.orders, err = openOrders(ctx, made.proxy.control)
	if err != nil {
		_ = made.proxy.control.Close()

		return made, err
	}

	made.messages, made.certificate, err = signedIn(ctx, made.orders)

	return made, err
}

// signedIn waits for the proxy's first message, which says that the guest has signed in.
func signedIn(ctx context.Context, proxy *orders) (*inbox, string, error) {
	received, err := proxy.messages(ctx)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %w", errSignedIn, err)
	}

	said, open := <-received.messages

	switch {
	case !open:
		return nil, "", fmt.Errorf(
			"%w: %w",
			errSignedIn,
			errors.Join(context.Cause(ctx), received.err),
		)
	case said.Kind != workloads.ProxySignedIn ||
		!x509.NewCertPool().AppendCertsFromPEM([]byte(said.Certificate)):
		return nil, "", fmt.Errorf("%w: %w", errSignedIn, errUnknown)
	}

	return received, said.Certificate, nil
}

func prepare(ctx context.Context, start vmprovider.Boot) (handover.Document, error) {
	var none handover.Document

	if start.Receipt.Stopped {
		return none, errStopped
	}

	err := ctx.Err()
	if err != nil {
		return none, fmt.Errorf("the claimed start has ended: %w", err)
	}

	if len(start.Receipt.Command) == 0 {
		return none, errNoCommand
	}

	err = proxyproc.DisableCoreDumps()
	if err != nil {
		return none, fmt.Errorf("disable core dumps before reading credentials: %w", err)
	}

	document, err := describe(start)
	if err != nil {
		return none, err
	}

	document.Credentials, err = credentials(ctx, start.ServerSocket, start.Claim)
	if err != nil {
		return none, err
	}

	return document, nil
}

func describe(start vmprovider.Boot) (handover.Document, error) {
	var none handover.Document

	cert := start.Identity.Certificate
	if len(cert.Certificate) == 0 || len(start.Identity.Guest) == 0 {
		return none, errGuestIdentity
	}

	key, err := x509.MarshalPKCS8PrivateKey(cert.PrivateKey)
	if err != nil {
		return none, errGuestKey
	}

	defer clear(key)

	return handover.Document{
		WorkloadID:       start.ID,
		LLMProfile:       start.Receipt.LLMProfile,
		ServerSocket:     start.ServerSocket,
		HostCertificate:  cert.Certificate[0],
		HostKey:          handover.NewKey(key),
		GuestCertificate: start.Identity.Guest,
		AllowPrivate:     nil,
		Credentials:      nil,
	}, nil
}

func acceptFile(ctx context.Context, listener net.Listener) (*os.File, error) {
	stop := context.AfterFunc(ctx, func() { _ = listener.Close() })
	defer stop()

	guest, err := listener.Accept()
	_ = listener.Close()

	if err != nil {
		return nil, fmt.Errorf("accept the boot's guest: %w", errors.Join(context.Cause(ctx), err))
	}

	defer func() { _ = guest.Close() }()

	descriptor, err := proxyproc.GuestFile(guest)
	if err != nil {
		return nil, fmt.Errorf("pass the guest's socket to the workload proxy: %w", err)
	}

	return descriptor, nil
}

func createAndStart(ctx context.Context, proxy booted, start vmprovider.Boot) error {
	err := proxy.orders.create(ctx, container(start, proxy.certificate, proxy.github))
	if err != nil {
		return fmt.Errorf("create the claimed start's container: %w", err)
	}

	if start.SignedIn != nil {
		start.SignedIn()
	}

	if start.Created != nil {
		err := start.Created()
		if err != nil {
			return fmt.Errorf("record that the container was created: %w", err)
		}
	}

	if start.OnAttach != nil && !start.OnAttach() {
		return errStopped
	}

	err = proxy.orders.start(ctx)
	if err != nil {
		return fmt.Errorf("start the claimed start's container: %w", err)
	}

	if start.Ran != nil {
		start.Ran()
	}

	return nil
}

func container(
	start vmprovider.Boot, certificate string, github bool,
) workloads.GuestContainer {
	create := start.Create
	create.Hold, create.TTY, create.Stdin = false, false, false
	setEnvironment(&create, start.Receipt.LLMProfile, certificate, github)

	return create
}
