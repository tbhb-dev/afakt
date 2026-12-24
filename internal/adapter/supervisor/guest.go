// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package supervisor keeps the only session of a VM's guest, from the sign-in
// to its end. It's the same on each system.
package supervisor

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

// signInLimit is how long Start waits for the guest's sign-in.
const signInLimit = time.Minute

var (
	errRefused   = errors.New("the guest and its supervisor refused each other's certificates")
	errVMEnded   = errors.New("the VM ended before its guest signed in")
	errNoAttempt = errors.New("none")
	errNoTunnel  = errors.New("the guest may not connect to anything")
)

// Config is what Start needs to know about a workload.
type Config struct {
	Host *shared.Host
	// SignedIn is called once, when the guest has signed in.
	SignedIn func()
}

// Guest is a guest that has signed in.
type Guest struct {
	port    *guestPort
	running sync.WaitGroup // what Close waits for

	// The first result of the sign-in counts. It's in control or in failed once
	// settled closes.
	decided atomic.Bool
	settled chan struct{}
	control *guestconn.Control
	failed  error
	last    atomic.Pointer[error] // why the newest connection ended

	ended chan struct{}
	why   error // set before ended closes
}

// Start waits for the guest to sign in on listener, and closes listener then.
// ctx only limits that. The guest then stays until Close. After an error,
// nothing stays.
func Start(ctx context.Context, listener net.Listener, config Config) (*Guest, error) {
	guest := &Guest{ //nolint:exhaustruct_v5 // the rest starts at zero
		settled: make(chan struct{}), ended: make(chan struct{}),
	}
	guest.last.Store(&errNoAttempt)
	guest.port = newPort(listener, func() { guest.settle(nil, errVMEnded) })

	guest.running.Go(func() {
		session := guestconn.Config{ //nolint:exhaustruct_v5 // no container exits yet
			Dial: func(context.Context, string, uint16) (guestconn.Conn, error) {
				return nil, errNoTunnel
			},
			Ready: func(control *guestconn.Control) { guest.settle(control, nil) },
			Ended: guest.attempted,
		}
		err := guestconn.Serve(context.WithoutCancel(ctx), guest.port, config.Host, session)
		// This only counts if Serve couldn't start.
		guest.settle(nil, cmp.Or(err, errVMEnded))
	})

	err := guest.signIn(ctx)
	if err != nil {
		guest.Close()

		return nil, err
	}

	guest.running.Go(func() {
		<-guest.control.Done()

		guest.why = guest.control.Err()
		close(guest.ended)
	})
	config.SignedIn()

	return guest, nil
}

// Ended is closed once the guest is of no use anymore.
func (g *Guest) Ended() <-chan struct{} { return g.ended }

// Err is why, once Ended is closed.
func (g *Guest) Err() error { return g.why }

// Close ends the session, and returns once nothing of it runs anymore. The guest
// then powers itself off.
func (g *Guest) Close() {
	_ = g.port.Close()

	g.running.Wait()
}

// signIn waits for the first result of the sign-in, and returns its error.
func (g *Guest) signIn(ctx context.Context) error {
	limit := time.NewTimer(signInLimit)
	defer limit.Stop()

	select {
	case <-g.settled:
	case <-limit.C:
		g.settle(nil, fmt.Errorf("no sign-in from the guest within a minute: the VM image may not "+
			"belong to this afakt, or the computer is busy (last attempt: %w)", *g.last.Load()))
	case <-ctx.Done():
		g.settle(nil, fmt.Errorf("stopped waiting for the guest's sign-in: %w", ctx.Err()))
	}

	<-g.settled // another result may have been first

	return g.failed
}

// settle ends the sign-in with the guest's control stream or with an error, and
// closes the VM's port. The result is there before the port closes, so that the
// closed port doesn't count as the end of the VM.
func (g *Guest) settle(control *guestconn.Control, failure error) {
	if !g.decided.CompareAndSwap(false, true) {
		return
	}

	g.control, g.failed = control, failure
	g.port.shut()
	close(g.settled)
}

// attempted hears why a connection ended. The guest tries again, unless trying
// again can't help.
func (g *Guest) attempted(reason error) {
	switch {
	case errors.Is(reason, shared.ErrRefused):
		g.settle(nil, errRefused)
	case guestconn.IsViolation(reason):
		g.settle(nil, fmt.Errorf("the guest's sign-in failed: %w", reason))
	default:
		g.last.Store(&reason)
	}
}
