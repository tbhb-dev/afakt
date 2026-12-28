// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package supervisor keeps the only session of a VM's guest, from the sign-in
// to its end. It's the same on each system. Once the guest has signed in, it has
// 20 seconds to set its clock and to start its container.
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

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
	"go.tbhb.dev/afakt/internal/support/wire"
)

const (
	// signInLimit is how long Start waits for the guest's sign-in.
	signInLimit = time.Minute
	// containerLimit is how long the rest of Start may take: the clock, and then
	// the container.
	containerLimit = 20 * time.Second
	// clockCallLimit is how long the guest gets for one syncClock call at boot.
	clockCallLimit = 5 * time.Second
	// clockDelay is how long the host waits before it sends syncClock again.
	clockDelay = 100 * time.Millisecond
)

var (
	errRefused   = errors.New("the guest and its supervisor refused each other's certificates")
	errVMEnded   = errors.New("the VM ended before its guest signed in")
	errNoAttempt = errors.New("none")
	errMainLost  = errors.New("the guest lost track of the workload's main process")
	errNoTunnel  = errors.New("the guest may not connect to anything")
	errNetwork   = errors.New("set up the network")
)

var errImageTooOld = errors.New("the workload's image is too old for a terminal")

// Config is what Start needs to know about a workload.
type Config struct {
	Host *shared.Host
	// SignedIn is called once, when the guest has signed in.
	SignedIn func()
	Create   guestv1.ContainerCreateParams
	// OnAttach, if set, makes the main process wait for the first Attach. It
	// then starts only if OnAttach returns true.
	OnAttach func() bool
	// Exited gets the main process's exit code, once. It can come before Start
	// returns. It mustn't block, or call Close.
	Exited func(code int)
	// Dial connects a tunnel of the guest to a name and a port. The guest chose
	// both, so Dial decides whether it may reach them. Nil refuses every tunnel.
	// Dial can run as soon as the guest has signed in, many times at once, and has
	// to return when ctx ends. After an error, its Conn has to be a plain nil.
	//
	// The guest gets the same refusal for each error, and nothing of its text: the
	// reason would tell a program which internal names exist. Nothing logs it here
	// yet, so Dial has to. The Kind of a network.DeniedError belongs in the host's
	// log alone.
	Dial guestconn.Dialer
	// WallClock returns the host's wall time. Nil uses time.Now.
	//
	//exhaustruct:optional
	WallClock func() time.Time
}

// noDialer refuses every tunnel.
type noDialer struct{}

func (noDialer) Dial(context.Context, string, uint16) (interface {
	net.Conn
	CloseWrite() error
}, error,
) {
	return nil, errNoTunnel
}

// Guest is a guest that has signed in.
type Guest struct {
	config  Config
	port    *guestPort
	running sync.WaitGroup // what Close waits for

	// The first result of the sign-in counts. It's in control or in failed once
	// settled closes.
	decided atomic.Bool
	settled chan struct{}
	control *guestconn.Control
	failed  error
	last    atomic.Pointer[error] // why the newest connection ended

	// Start records the sample the guest used. Watch keeps its own baseline.
	syncedWall, syncedMono time.Time

	places chan struct{} // each open command holds one
	main   mainProcess

	ending sync.Once
	ended  chan struct{}
	why    error // set before ended closes
}

// Start waits for the guest to sign in on listener, and makes its container.
// ctx only limits that. The guest then stays until Close. After an error,
// nothing stays, and listener is closed.
func Start(ctx context.Context, listener net.Listener, config Config) (*Guest, error) {
	if config.Dial == nil {
		config.Dial = noDialer{}
	}

	guest := &Guest{ //nolint:exhaustruct_v5 // the rest starts at zero
		config: config, settled: make(chan struct{}), ended: make(chan struct{}),
		places: make(chan struct{}, maxCommands),
		main: mainProcess{ //nolint:exhaustruct_v5 // unclaimed
			settled: make(chan struct{}), outputDone: make(chan struct{}),
		},
	}
	guest.last.Store(&errNoAttempt)
	guest.port = newPort(listener, func() { guest.settle(nil, errVMEnded) })

	guest.running.Go(func() {
		session := guestconn.Config{
			Dial:   config.Dial,
			Ready:  func(control *guestconn.Control) { guest.settle(control, nil) },
			Exited: guest.exited,
			Ended:  guest.attempted,
		}
		err := guestconn.Serve(context.WithoutCancel(ctx), guest.port, config.Host, session)
		// This only counts if Serve couldn't start.
		guest.settle(nil, cmp.Or(err, errVMEnded))
	})

	err := guest.start(ctx)
	if err != nil {
		guest.Close()

		return nil, err
	}

	return guest, nil
}

// Ended is closed once the guest is of no use anymore.
func (g *Guest) Ended() <-chan struct{} { return g.ended }

// Err is why, once Ended is closed.
func (g *Guest) Err() error {
	// A guest that crashes can't say so, and a closed connection may be all there is.
	if errors.Is(g.why, guestconn.ErrLost) {
		return fmt.Errorf("%w: the guest's kernel or its own program may have crashed", g.why)
	}

	return g.why
}

// Close ends the session, and returns once nothing of it runs anymore. The guest
// then powers itself off.
func (g *Guest) Close() {
	_ = g.port.Close()

	g.running.Wait()
}

// start takes a new guest from its sign-in to its container.
func (g *Guest) start(ctx context.Context) error {
	err := g.signIn(ctx)
	if err != nil {
		return err
	}

	g.running.Go(func() {
		<-g.control.Done()
		g.end(g.control.Err())
	})
	g.config.SignedIn()

	boot, cancel := context.WithTimeout(ctx, containerLimit)
	defer cancel()

	err = g.syncClock(boot)
	if err != nil {
		if late(err) && ctx.Err() == nil && errors.Is(boot.Err(), context.DeadlineExceeded) {
			return fmt.Errorf("the guest's clock isn't set: the computer may be busy: %w", err)
		}

		return fmt.Errorf("the guest's clock isn't set: %w", err)
	}

	err = g.call(boot, "container.create", g.config.Create)
	if err == nil && g.config.OnAttach == nil {
		//nolint:exhaustruct_v5 // only the name, so its output goes nowhere
		err = g.call(
			boot,
			"container.start",
			guestv1.ContainerStartParams{Name: g.config.Create.Name},
		)
	}

	if err != nil {
		return fmt.Errorf("container did not start: %w", containerError(err))
	}

	return nil
}

// containerError replaces guest reasons that people shouldn't see raw.
func containerError(err error) error {
	answer, ok := errors.AsType[*guestconn.GuestError](err)
	if ok && answer.Data.Reason == "streams_unsupported" {
		return errImageTooOld
	}

	return networkError(err)
}

// networkError says in afakt's own words which part of the guest's network
// failed. The guest's text stays out, because it can have paths and output of
// commands. Any other error stays as it is.
func networkError(err error) error {
	parts := map[string]string{
		"network_names":    "the guest refused the names that programs may look up",
		"network_dns":      "the guest's name server did not start",
		"network_resolver": "the guest couldn't write its resolv.conf",
		"network_capture":  "the guest can't capture the connections of programs",
		"network_setup":    "the guest gave no known reason",
	}

	answer, ok := errors.AsType[*guestconn.GuestError](err)
	if ok && parts[answer.Data.Reason] != "" {
		return fmt.Errorf("%w: %s", errNetwork, parts[answer.Data.Reason])
	}

	return err
}

// signIn waits for the first result of the sign-in, and returns its error.
func (g *Guest) signIn(ctx context.Context) error {
	limit := time.NewTimer(signInLimit)
	defer limit.Stop()

	select {
	case <-g.settled:
	case <-limit.C:
		g.settle(nil, fmt.Errorf("no sign-in from the guest within a minute: the VM image may not "+
			"belong to this afakt, the computer may be busy, or the guest's kernel may have crashed "+
			"(last attempt: %w)", *g.last.Load()))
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
		// TLS can quote what the guest offered.
		g.settle(nil, fmt.Errorf("%w: %s", errRefused, wire.Quote(reason.Error())))
	case guestconn.IsViolation(reason):
		g.settle(nil, fmt.Errorf("the guest's sign-in failed: %w", reason))
	default:
		g.last.Store(&reason)
	}
}

// syncClock sets the guest's clock. A late guest gets the newer time.
func (g *Guest) syncClock(ctx context.Context) error {
	meta := &guestv1.Meta{ //nolint:exhaustruct_v5 // only timeout_ms
		TimeoutMs: new(int(clockCallLimit / time.Millisecond)),
	}

	// ast-grep-ignore: fault-handling-003 -- Sends a late guest the newer time, up to containerLimit.
	for {
		wall, mono := g.clock()

		err := g.call(ctx, "syncClock", guestv1.SyncClockParams{
			UnderscoreMeta: meta,
			Now:            wall.UTC().Format(time.RFC3339Nano),
		})
		if err == nil {
			g.syncedWall, g.syncedMono = wall, mono

			return nil
		}

		if !late(err) || ctx.Err() != nil {
			return err
		}

		// A guest can say at once that it's late.
		select {
		case <-ctx.Done():
			return fmt.Errorf("%w, after %w", ctx.Err(), err)
		case <-time.After(clockDelay):
		}
	}
}

// clock samples the host's wall time and its clock that can stop during sleep.
func (g *Guest) clock() (time.Time, time.Time) {
	now := time.Now()
	if g.config.WallClock != nil {
		return g.config.WallClock().Round(0), now
	}

	return now.Round(0), now
}

// setClock corrects a running guest once, using the default call deadline.
func (g *Guest) setClock(ctx context.Context, wall time.Time) error {
	//nolint:exhaustruct_v5 // no _meta
	params := guestv1.SyncClockParams{Now: wall.UTC().Format(time.RFC3339Nano)}

	//nolint:wrapcheck // Watch checks the session error
	return g.control.Call(ctx, "syncClock", params, nil)
}

// late reports whether a call ran out of time, on either end.
func late(err error) bool {
	answer, ok := errors.AsType[*guestconn.GuestError](err)

	return errors.Is(err, context.DeadlineExceeded) ||
		ok && answer.Code == guestv1.ErrorCodeDeadlineExceeded
}

// call runs one method in the guest. If the session is over, the error says why.
func (g *Guest) call(ctx context.Context, name string, params any) error {
	err := g.control.Call(ctx, name, params, nil)
	if errors.Is(err, guestconn.ErrSessionEnded) {
		return g.control.Err() //nolint:wrapcheck // the callers add context
	}

	return err //nolint:wrapcheck // the callers add context
}

// exited hears how the main process ended. Only a lost one has no code.
func (g *Guest) exited(params guestv1.ContainerExitedParams) {
	g.main.settle(exited, nil) // It can come before the answer to the start.

	if params.Code == nil {
		g.end(errMainLost)

		return
	}

	g.config.Exited(*params.Code)
}

// end closes Ended. The first reason stays.
func (g *Guest) end(why error) {
	g.ending.Do(func() {
		g.why = why
		close(g.ended)
	})
}
