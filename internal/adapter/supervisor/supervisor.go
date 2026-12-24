// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package supervisor owns the only session of a VM's guest, from the sign-in to
// its end.
package supervisor

import (
	"cmp"
	"context"
	"errors"
	"net"
	"sync"

	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

var (
	errRefused = errors.New("the guest and its supervisor refused each other's certificates")
	errVMEnded = errors.New("the VM ended before its guest signed in")
	errNone    = errors.New("none")
	errTunnel  = errors.New("the guest may not open a tunnel")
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
	running sync.WaitGroup
	ended   chan struct{}
	why     error // set before ended closes
}

// Start waits for the guest to sign in on listener, and then closes listener.
// ctx only limits that. The guest then stays until Close.
func Start(ctx context.Context, listener net.Listener, config Config) (*Guest, error) {
	//nolint:exhaustruct_v5 // nothing has happened yet
	first := &signIn{outcome: make(chan outcome, 1), last: errNone}
	guest := &Guest{ //nolint:exhaustruct_v5 // it runs, and hasn't ended
		port: &guestPort{ //nolint:exhaustruct_v5 // it's open
			Listener: listener, over: make(chan struct{}),
			closed: func() { first.settle(nil, errVMEnded) },
		},
		ended: make(chan struct{}),
	}

	guest.running.Go(func() {
		// Close ends this, and not ctx.
		serving := context.WithoutCancel(ctx)
		//nolint:exhaustruct_v5 // no container starts, so none exits
		err := guestconn.Serve(serving, guest.port, config.Host, guestconn.Config{
			Dial: func(context.Context, string, uint16) (guestconn.Conn, error) {
				return nil, errTunnel
			},
			Ready: func(control *guestconn.Control) { first.settle(control, nil) },
			Ended: first.failed,
		})
		first.settle(nil, cmp.Or(err, errVMEnded))
	})

	control, err := first.wait(ctx)
	if err != nil {
		guest.Close()

		return nil, err
	}

	guest.running.Go(func() {
		<-control.Done()

		guest.why = control.Err()
		close(guest.ended)
	})

	// No other connection reaches the host from now on. The open one stays.
	_ = listener.Close()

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
