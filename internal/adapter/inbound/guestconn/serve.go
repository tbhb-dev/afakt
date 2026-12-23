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

type server struct {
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
// listener is closed. It then closes the listener and every connection.
func Serve(ctx context.Context, listener net.Listener, host *shared.Host) error {
	checker, err := wirecheck.New(guestv1.Schemas)
	if err != nil {
		return fmt.Errorf("guest schemas: %w", err)
	}

	srv := &server{ //nolint:exhaustruct_v5 // no session yet
		host: host, checker: checker, unready: make(chan struct{}, maxUnready),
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
		s.current.end()
	}

	s.current, s.newest = next, seq

	return true
}
