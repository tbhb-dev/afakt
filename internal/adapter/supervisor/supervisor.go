// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package supervisor owns the only session of a VM's guest, from the sign-in to
// its end.
package supervisor

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

const (
	// signInLimit is for the sign-in and the guest's clock.
	signInLimit = time.Minute
	// containerLimit is for creating and starting the container.
	containerLimit = 20 * time.Second
)

var (
	errRefused = errors.New("the guest and its supervisor refused each other's certificates")
	errVMEnded = errors.New("the VM ended before its guest signed in")
	errNone    = errors.New("none")
	errLost    = errors.New("the guest can't say how the main process ended")
	errTunnel  = errors.New("the guest may not open a tunnel")
)

// Config is what Start needs to know about a workload. Only OnAttach may be nil.
type Config struct {
	Host *shared.Host
	// SignedIn is called once, when the guest has signed in.
	SignedIn func()
	Create   guestv1.ContainerCreateParams
	// OnAttach, if set, makes the main process wait for the first Attach. It
	// then starts only if OnAttach returns true.
	OnAttach func() bool
	// Exited gets the main process's exit code, once. It mustn't block.
	Exited func(code int)
}

// Guest is a guest that has signed in.
type Guest struct {
	port    *guestPort
	running sync.WaitGroup

	ending sync.Once
	ended  chan struct{}
	why    error // set before ended closes
}

// Start waits for the guest to sign in on listener, and makes its container.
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
		err := guestconn.Serve(serving, guest.port, config.Host, guestconn.Config{
			Dial: func(context.Context, string, uint16) (guestconn.Conn, error) {
				return nil, errTunnel
			},
			Ready: func(control *guestconn.Control) { first.settle(control, nil) },
			Exited: func(params guestv1.ContainerExitedParams) {
				if params.Code == nil { // only when it's lost
					guest.end(errLost)
				} else {
					config.Exited(*params.Code)
				}
			},
			Ended: first.failed,
		})
		first.settle(nil, cmp.Or(err, errVMEnded))
	})

	err := guest.boot(ctx, first, config)
	if err != nil {
		guest.Close()

		return nil, err
	}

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

// boot takes the guest from its sign-in to its container.
func (g *Guest) boot(ctx context.Context, first *signIn, config Config) error {
	signing, stop := context.WithTimeout(ctx, signInLimit)
	defer stop()

	control, err := first.wait(ctx, signing)
	if err != nil {
		return err
	}

	g.running.Go(func() {
		<-control.Done()
		g.end(control.Err())
	})

	// No other connection reaches the host from now on. The open one stays.
	_ = g.port.Listener.Close()

	config.SignedIn()

	err = syncClock(signing, control)
	if err != nil {
		return fmt.Errorf("the guest's clock wasn't set: %w", err)
	}

	starting, cancel := context.WithTimeout(ctx, containerLimit)
	defer cancel()

	err = call(starting, control, "container.create", config.Create)
	if err == nil && config.OnAttach == nil {
		//nolint:exhaustruct_v5 // nobody reads its output
		main := guestv1.ContainerStartParams{Name: config.Create.Name}
		err = call(starting, control, "container.start", main)
	}

	if err != nil {
		return fmt.Errorf("container did not start: %w", err)
	}

	return nil
}

// end records why the guest is of no use anymore. The first reason stays.
func (g *Guest) end(why error) {
	g.ending.Do(func() {
		g.why = why
		close(g.ended)
	})
}

// syncClock sets the guest's clock. A guest that's late gets the time again,
// because the one that it has is old by then.
func syncClock(ctx context.Context, control *guestconn.Control) error {
	for {
		now := time.Now().UTC().Format(time.RFC3339Nano)
		//nolint:exhaustruct_v5 // the method's own time limit
		err := call(ctx, control, "syncClock", guestv1.SyncClockParams{Now: now})
		// The guest has a time limit too, and it's the shorter one.
		answer, ok := errors.AsType[*guestconn.GuestError](err)
		late := errors.Is(err, context.DeadlineExceeded) ||
			ok && answer.Code == guestv1.ErrorCodeDeadlineExceeded

		if !late || ctx.Err() != nil {
			return err
		}
	}
}

// call runs a method whose result says nothing. If the session ends meanwhile,
// the error is the reason for that.
func call(ctx context.Context, control *guestconn.Control, method string, params any) error {
	err := control.Call(ctx, method, params, nil)
	if errors.Is(err, guestconn.ErrSessionEnded) {
		return control.Err() //nolint:wrapcheck // boot says what failed
	}

	return err //nolint:wrapcheck // boot says what failed
}
