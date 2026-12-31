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
	errStopped       = errors.New("the claimed instance has a stop")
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
	instance vmprovider.Boot,
) (vmprovider.Session, error) {
	defer func() { _ = instance.Guest.Close() }()

	ctx, cancel := lifetime(ctx, instance.Receipt)

	proxy, guest, environment, err := s.connect(ctx, instance)
	if err != nil {
		cancel()

		if proxy != nil {
			<-proxy.done
		}

		return nil, err
	}

	mainTaskID := "main"

	err = createAndStart(ctx, guest, instance, environment, mainTaskID)
	if err != nil {
		cancel()

		_ = guest.Close()

		<-proxy.done

		return nil, err
	}

	drain, cutOutput := context.WithCancel(ctx)
	session := &session{
		guest: guest, proxy: proxy, container: instance.Create.Name, cancel: cancel,
		ended: make(chan struct{}), outputDone: make(chan struct{}), cutOutput: cutOutput, err: nil,
		exited: make(chan struct{}),
	}

	go session.drainOutput(drain, mainTaskID, cmp.Or(s.OutputDir, "."), s.Stderr)
	go session.awaitExit(ctx, instance.Exited, cmp.Or(s.DrainLimit, drainLimit), s.Stderr)

	if instance.Receipt.StdinContent != nil {
		go session.feed(ctx, mainTaskID, instance.Input, s.Stderr)
	}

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
	ctx context.Context, instance vmprovider.Boot,
) (*proxyProcess, *guestclient.Session, containerEnvironment, error) {
	var environment containerEnvironment

	document, placeholders, err := prepare(ctx, instance)
	if err != nil {
		return nil, nil, environment, err
	}

	defer clear(document.Credentials)

	environment.github = len(document.Credentials) != 0
	environment.placeholders = placeholders

	conn, err := acceptFile(ctx, instance.Guest)
	if err != nil {
		return nil, nil, environment, err
	}

	defer func() { _ = conn.Close() }()

	proxy, certificate, err := startProxy(ctx, s.Proxy, s.Stderr, conn, document)
	if err != nil {
		return nil, nil, environment, err
	}

	environment.certificate = certificate

	guest, err := guestclient.ConnectPlain(ctx, proxy.control)
	if err != nil {
		_ = proxy.control.Close()

		return proxy, nil, environment, fmt.Errorf("open the guest control session: %w", err)
	}

	return proxy, guest, environment, nil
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

	answer, err := credentials(ctx, instance.ServerSocket, instance.Claim)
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
	instance vmprovider.Boot,
	environment containerEnvironment,
	taskID string,
) error {
	clock := guestclient.Clock{Now: time.Now().UTC().Format(time.RFC3339Nano)}

	_, err := guest.SyncClockWithResponse(ctx, clock)
	if err != nil {
		return fmt.Errorf("set the guest's clock: %w", err)
	}

	create := instance.Create
	create.Hold, create.Tty, create.Stdin = false, false, instance.Receipt.StdinContent != nil
	environment.apply(&create, instance.Receipt.LLMProfile)

	err = createContainer(ctx, guest, instance, create)
	if err != nil {
		return err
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

	request := guestclient.ContainerStart{TaskId: &taskID, TtySize: nil}

	_, err = guest.StartContainerWithResponse(ctx, create.Name, request)
	if err != nil {
		return fmt.Errorf("start the claimed instance's container: %w", err)
	}

	if instance.Ran != nil {
		instance.Ran()
	}

	return nil
}

// createContainer creates the claimed instance's container, which mounts the
// workspace, so the workspace gets its files first.
func createContainer(
	ctx context.Context, guest *guestclient.Session, instance vmprovider.Boot,
	create guestclient.ContainerCreate,
) error {
	err := hydrate(ctx, guest, instance, create)
	if err != nil {
		return err
	}

	_, err = guest.CreateContainerWithResponse(ctx, create)
	if err != nil {
		return fmt.Errorf("create the claimed instance's container: %w", err)
	}

	return nil
}
