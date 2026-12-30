// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package health

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"
)

const (
	// StopLimit is how long the running requests of a server that stops get.
	StopLimit = 30 * time.Second
	// cleanup is how long the handlers of cut requests get to return.
	cleanup = 2 * time.Second
)

// Stop is the end of a server that's asked to stop. All its listeners share one. From the
// request to stop, they refuse new requests with status 503, and they stay open while a
// running request on any of them has time left.
type Stop struct {
	limit time.Duration
	asked chan struct{} // Closed at the request to stop.
	idle  chan struct{} // Closed once asked and no request runs.

	mu       sync.Mutex
	running  int
	deadline time.Time // Zero until the request to stop.
}

// NewStop returns a Stop whose running requests get limit.
func NewStop(limit time.Duration) *Stop {
	stop := new(Stop)
	stop.limit, stop.asked, stop.idle = limit, make(chan struct{}), make(chan struct{})

	return stop
}

// Asked is closed at the request to stop.
func (s *Stop) Asked() <-chan struct{} { return s.asked }

// Count counts the requests that next handles, and refuses new ones after the request to
// stop. A handler that it doesn't wrap, such as a probe, goes on answering.
func (s *Stop) Count(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if !s.add(1) {
			// Without this, net/http reads the body before it sends the answer.
			writer.Header().Set("Connection", "close")
			http.Error(writer, "the server is about to stop, so try again shortly",
				http.StatusServiceUnavailable)

			return
		}

		defer s.add(-1)

		next.ServeHTTP(writer, request)
	})
}

// Run is [Run] for a listener of a server that ends with s. The end of ctx is the request
// to stop. A request that still runs at the limit loses its connection, its context ends,
// and Run returns an error. srv.Handler comes from Count. It sets srv.BaseContext.
func (s *Stop) Run(
	ctx context.Context, log *slog.Logger, listener net.Listener, srv *http.Server, message string,
) error {
	requests, cut := context.WithCancel(context.WithoutCancel(ctx))
	defer cut()

	srv.BaseContext = func(net.Listener) context.Context { return requests }

	return serve(ctx, log, listener, srv, message, func() error { return s.drain(ctx, srv, cut) })
}

// add changes the number of running requests. It adds none after the request to stop.
func (s *Stop) add(change int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if change > 0 && !s.deadline.IsZero() {
		return false
	}

	s.running += change
	s.settle()

	return true
}

// ask takes the request to stop, and returns when the running requests have to end. Only
// the first call counts.
func (s *Stop) ask() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.deadline.IsZero() {
		s.deadline = time.Now().Add(s.limit)
		close(s.asked)
		s.settle()
	}

	return s.deadline
}

// settle closes idle. Once asked, the number only goes down, so it reaches 0 once.
func (s *Stop) settle() {
	if s.running == 0 && !s.deadline.IsZero() {
		close(s.idle)
	}
}

func (s *Stop) drain(ctx context.Context, srv *http.Server, cut context.CancelFunc) error {
	deadline := time.Now().Add(s.limit)
	stopping := ctx.Err() != nil // Else only this listener failed, and the server goes on.

	if stopping {
		deadline = s.ask()
	}

	until, cancel := context.WithDeadline(context.WithoutCancel(ctx), deadline)
	defer cancel()

	if stopping {
		select {
		case <-s.idle: // No listener runs a request.
		case <-until.Done():
		}
	}

	err := srv.Shutdown(until) // It waits for the last answers to leave.
	if err != nil {
		_ = srv.Close() // Before cut, so that no cut answer looks whole.

		cut()

		select { // The handlers get a moment to clean up.
		case <-s.idle:
		case <-time.After(cleanup):
		}
	}

	return errors.Join(err)
}
