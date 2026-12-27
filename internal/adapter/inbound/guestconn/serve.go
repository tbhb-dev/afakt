// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

const (
	// maxUnready is the most connections without an accepted hello, and
	// maxAdmitted the most that Serve admits within a second. It closes any
	// more at once.
	maxUnready  = 4
	maxAdmitted = 10
	acceptDelay = 100 * time.Millisecond
)

// The reasons why a connection ends, beside ErrLimit and the errors of the
// handshake.
var (
	// ErrNoHello is a guest whose hello wasn't accepted in time.
	ErrNoHello = errors.New("guest sent no hello in time")
	// ErrStream is a guest that opened a stream that it may not open.
	ErrStream = errors.New("guest opened a stream that isn't allowed")
	// ErrSuperseded is a connection that lost to another one: to a newer
	// session, or to the one whose control stream opened.
	ErrSuperseded = errors.New("another guest session took over")
	// ErrStopped is a session that Serve ended because it ends.
	ErrStopped = errors.New("stopped serving the guest")
	// ErrLost is a connection that closed for any other reason: the guest
	// closed it, or broke HTTP/2.
	ErrLost = errors.New("guest connection lost")
)

// Config is what the caller of Serve gives it.
type Config struct {
	Dial Dialer
	// Ready gets the control stream of a session once it's open, in a goroutine
	// of its own. Nothing waits for it to return. Only one session of a Serve
	// gets this far.
	Ready func(*Control)
	// Exited is told how a container's first process ended, at most once for
	// each container.start, and before the Ended of its session. The guest isn't
	// read until it returns, so it mustn't block, or wait for a call or for
	// Control.Done.
	Exited func(guestv1.ContainerExitedParams)
	// Ended is told why each accepted connection ended. A connection that was
	// closed because of the limits on new connections and on those without a
	// hello gets no call. Calls can overlap. A stray connection gets one too, so
	// only Control.Done says that a session is over.
	Ended func(reason error)
}

type server struct {
	config Config
	// A tunnel takes a slot while it's open.
	tunnels chan struct{}

	host    *shared.Host
	checker *wirecheck.Checker
	// A send takes a slot, and a receive frees it.
	unready chan struct{}
	// When the last connections were admitted. Only Serve's loop uses it.
	admitted []time.Time

	mu      sync.Mutex
	current *session
	newest  int // the highest session_seq that a hello had
	// chosen is the session whose control stream opened. It's set once, before
	// decided ends taken.
	chosen  *session
	taken   context.Context //nolint:containedctx // ends as chosen is set
	decided context.CancelFunc
}

// Serve accepts the connections of one workload's VM and serves a session on
// each that authenticates, one session at a time. It ends when ctx ends or the
// listener is closed. It then closes the listener and every connection, and
// returns once no stream is served anymore.
func Serve(ctx context.Context, listener net.Listener, host *shared.Host, config Config) error {
	checker, err := wirecheck.New(guestv1.Schemas)
	if err != nil {
		return fmt.Errorf("guest schemas: %w", err)
	}

	srv := &server{ //nolint:exhaustruct_v5 // no session yet
		host: host, checker: checker, unready: make(chan struct{}, maxUnready),
		config: config, tunnels: make(chan struct{}, maxTunnels),
	}

	var connections sync.WaitGroup

	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(ctx, func() { _ = listener.Close() })

	srv.taken, srv.decided = context.WithCancel(context.Background())
	defer srv.decided()

	defer func() {
		cancel()
		stop()

		_ = listener.Close()

		connections.Wait()
	}()

	// Nothing here may wait for a connection to end: the listener on macOS
	// keeps each one that isn't accepted yet, without a limit.
	for {
		conn, err := listener.Accept()

		// A listener can still have connections ready after ctx ended.
		switch {
		case ctx.Err() != nil:
			if err == nil {
				_ = conn.Close()
			}

			return nil
		case errors.Is(err, net.ErrClosed):
			return nil
		case err != nil:
			time.Sleep(acceptDelay)
		case srv.admit(time.Now()):
			connections.Go(func() { srv.serve(ctx, conn) })
		default:
			_ = conn.Close()
		}
	}
}

// admit takes an unready slot for a new connection, unless one of the limits is
// reached. Only admitted connections count.
func (s *server) admit(now time.Time) bool {
	for len(s.admitted) > 0 && now.Sub(s.admitted[0]) >= time.Second {
		s.admitted = s.admitted[1:]
	}

	if len(s.admitted) >= maxAdmitted {
		return false
	}

	select {
	case s.unready <- struct{}{}:
		s.admitted = append(s.admitted, now)

		return true
	default:
		return false
	}
}

// adopt makes next the workload's session, and ends the one before it. It
// refuses a session that isn't newer, and each one once another is chosen.
func (s *server) adopt(next *session, seq int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if seq <= s.newest || s.chosen != nil {
		return false
	}

	if s.current != nil {
		s.current.end(ErrSuperseded)
	}

	s.current, s.newest = next, seq

	return true
}

// choose makes next, whose control stream opens, the only session from now on.
// It refuses one that a newer session has taken over from.
func (s *server) choose(next *session) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.current != next || s.chosen != nil {
		return false
	}

	s.chosen = next
	s.decided()

	return true
}
