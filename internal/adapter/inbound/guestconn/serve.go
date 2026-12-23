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
	// maxUnready is the most connections without an accepted hello. More wait
	// in the listener.
	maxUnready  = 4
	acceptDelay = 100 * time.Millisecond
)

// The reasons why a connection ends, beside ErrLimit and the errors of the
// handshake.
var (
	// ErrNoHello is a guest whose hello wasn't accepted in time.
	ErrNoHello = errors.New("guest sent no hello in time")
	// ErrStream is a guest that opened a stream that it may not open.
	ErrStream = errors.New("guest opened a stream that isn't allowed")
	// ErrSuperseded is a session that isn't the newest one.
	ErrSuperseded = errors.New("a newer guest session took over")
	// ErrStopped is a session that Serve ended because it ends.
	ErrStopped = errors.New("stopped serving the guest")
	// ErrLost is a connection that closed for any other reason: the guest
	// closed it, stopped answering, or broke HTTP/2.
	ErrLost = errors.New("guest connection lost")
)

// Config is what the caller of Serve gives it.
type Config struct {
	Dial Dial
	// Ready gets the control stream of a session once it's open, in a goroutine
	// of its own. Nothing waits for it to return.
	Ready func(*Control)
	// Exited is told how a container's first process ended, at most once for
	// each container.start, and before the Ended of its session. The guest isn't
	// read until it returns, so it mustn't block or wait for a call.
	Exited func(guestv1.ContainerExitedParams)
	// Ended is told why each accepted connection ended. Calls can overlap.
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

	mu      sync.Mutex
	current *session
	newest  int // the highest session_seq that a hello had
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

	defer func() {
		cancel()
		stop()

		_ = listener.Close()

		connections.Wait()
	}()

	for {
		select {
		case srv.unready <- struct{}{}:
		case <-ctx.Done():
			return nil
		}

		conn, err := listener.Accept()
		if errors.Is(err, net.ErrClosed) || (err != nil && ctx.Err() != nil) {
			return nil
		}

		if err != nil {
			<-srv.unready

			time.Sleep(acceptDelay)

			continue
		}

		connections.Go(func() { srv.serve(ctx, conn) })
	}
}

// adopt makes next the workload's session, and ends the one before it. It
// refuses a session that isn't newer.
func (s *server) adopt(next *session, seq int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if seq <= s.newest {
		return false
	}

	if s.current != nil {
		s.current.end(ErrSuperseded)
	}

	s.current, s.newest = next, seq

	return true
}
