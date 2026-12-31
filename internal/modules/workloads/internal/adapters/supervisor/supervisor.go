// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package supervisor starts the proxy and the main container of one boot.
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

	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyproc"
)

var (
	errStopped       = errors.New("the claimed start has a stop")
	errGuestIdentity = errors.New("the boot has an incomplete guest identity")
	errGuestKey      = errors.New("encode the boot's private key")
)

// Supervisor starts the sibling proxy and manages its guest session.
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
// when the returned session ends or Supervise fails.
//
//nolint:ireturn // The VM provider owns the boot session contract.
func (s Supervisor) Supervise(
	ctx context.Context,
	start vmprovider.Boot,
) (vmprovider.Session, error) {
	defer func() { _ = start.Guest.Close() }()

	ctx, cancel := lifetime(ctx, start.Receipt)

	proxy, guest, certificate, github, err := s.connect(ctx, start)
	if err != nil {
		cancel()

		if proxy != nil {
			<-proxy.done
		}

		return nil, err
	}

	mainTaskID := "main"

	err = createAndStart(ctx, guest, start, certificate, github, mainTaskID)
	if err != nil {
		cancel()

		_ = guest.Close()

		<-proxy.done

		return nil, err
	}

	drain, cutOutput := context.WithCancel(ctx)
	session := &session{
		guest: guest, proxy: proxy, container: start.Create.Name, cancel: cancel,
		ended: make(chan struct{}), outputDone: make(chan struct{}), cutOutput: cutOutput, err: nil,
	}

	go session.drainOutput(drain, mainTaskID, cmp.Or(s.OutputDir, "."), s.Stderr)
	go session.awaitExit(ctx, start.Exited, cmp.Or(s.DrainLimit, drainLimit), s.Stderr)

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

func (s Supervisor) connect(
	ctx context.Context, start vmprovider.Boot,
) (*proxyProcess, *guestclient.Session, string, bool, error) {
	document, err := prepare(ctx, start)
	if err != nil {
		return nil, nil, "", false, err
	}

	defer clear(document.Credentials)

	conn, err := acceptFile(ctx, start.Guest)
	if err != nil {
		return nil, nil, "", false, err
	}

	defer func() { _ = conn.Close() }()

	proxy, certificate, err := startProxy(ctx, s.Proxy, s.Stderr, conn, document)
	if err != nil {
		return nil, nil, "", false, err
	}

	guest, err := guestclient.ConnectPlain(ctx, proxy.control)
	if err != nil {
		_ = proxy.control.Close()

		return proxy, nil, "", false, fmt.Errorf("open the guest control session: %w", err)
	}

	return proxy, guest, certificate, len(document.Credentials) != 0, nil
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

func createAndStart(
	ctx context.Context,
	guest *guestclient.Session,
	start vmprovider.Boot,
	certificate string,
	github bool,
	taskID string,
) error {
	clock := guestclient.Clock{Now: time.Now().UTC().Format(time.RFC3339Nano)}

	_, err := guest.SyncClockWithResponse(ctx, clock)
	if err != nil {
		return fmt.Errorf("set the guest's clock: %w", err)
	}

	create := container(start, certificate, github)

	err = createContainer(ctx, guest, start, create)
	if err != nil {
		return err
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

	request := guestclient.ContainerStart{TaskId: &taskID, TtySize: nil}

	_, err = guest.StartContainerWithResponse(ctx, create.Name, request)
	if err != nil {
		return fmt.Errorf("start the claimed start's container: %w", err)
	}

	if start.Ran != nil {
		start.Ran()
	}

	return nil
}

// createContainer creates the claimed start's container, which mounts the
// workspace, so the workspace gets its files first.
func createContainer(
	ctx context.Context, guest *guestclient.Session, start vmprovider.Boot,
	create guestclient.ContainerCreate,
) error {
	err := hydrate(ctx, guest, start, create)
	if err != nil {
		return err
	}

	_, err = guest.CreateContainerWithResponse(ctx, create)
	if err != nil {
		return fmt.Errorf("create the claimed start's container: %w", err)
	}

	return nil
}

func container(start vmprovider.Boot, certificate string, github bool) guestclient.ContainerCreate {
	create := start.Create
	create.Hold, create.Tty, create.Stdin = false, false, false
	setEnvironment(&create, start.Receipt.LLMProfile, certificate, github)

	return create
}
