// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package health serves /healthz and /readyz. Their answers have only the state of the
// program.
package health

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"
)

const (
	// Timeout is how long a listener here gives each part of a request.
	Timeout = 5 * time.Second
	maxBody = 25 << 20
)

// Checks probes only configured external clients.
type Checks map[string]func(context.Context) bool

// Enable adds the check for name when on says the service is configured. Without
// it, the service isn't probed at all and doesn't appear in the answer.
func (checks Checks) Enable(name string, on bool, check func(context.Context) bool) {
	if on {
		checks[name] = check
	}
}

// Health reports each check. It answers with the status notReady when one fails, or when the
// service stops.
func (checks Checks) Health(service context.Context, notReady int) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		states := map[string]bool{}
		ready := service.Err() == nil

		for name, check := range checks {
			ctx, cancel := context.WithTimeout(request.Context(), time.Second)
			states[name] = check(ctx) //nolint:contextcheck // Inherit the request deadline.

			cancel()

			ready = ready && states[name]
		}

		writer.Header().Set("Content-Type", "application/json")

		if !ready {
			writer.WriteHeader(notReady)
		}

		if len(states) > 0 {
			body, _ := json.Marshal(states) //nolint:errchkjson // Only string keys and booleans.
			_, _ = writer.Write(body)
		}
	}
}

// Handler answers /healthz and /readyz itself, and gives every other request to handler.
func Handler(service context.Context, handler http.Handler, checks Checks) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/", handler)

	alive := fmt.Sprintf(`{"status":"ok","pid":%d}`, os.Getpid())

	mux.HandleFunc("GET /healthz", func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(alive))
	})
	mux.HandleFunc("GET /readyz", checks.Health(service, http.StatusServiceUnavailable))

	return mux
}

// Server returns a server with the limits of every listener here.
func Server(handler http.Handler) *http.Server {
	return &http.Server{ //nolint:exhaustruct_v5 // Use net/http defaults for optional hooks.
		Handler:           http.MaxBytesHandler(handler, maxBody),
		ReadHeaderTimeout: Timeout,
		ReadTimeout:       Timeout,
		WriteTimeout:      Timeout,
		IdleTimeout:       Timeout,
	}
}

// CloseUnused makes srv.Shutdown close each connection that hasn't sent a request.
// Without it, Shutdown waits for such a connection until it's more than 5 seconds old, which
// can be longer than its limit. It takes srv.ConnState, so call it before srv serves.
func CloseUnused(srv *http.Server) {
	var (
		lock   sync.Mutex
		ending bool
		unused = map[net.Conn]struct{}{}
	)

	srv.ConnState = func(conn net.Conn, state http.ConnState) {
		lock.Lock()
		defer lock.Unlock()

		switch {
		case state != http.StateNew:
			delete(unused, conn)
		case ending: // It was accepted as the listener closed.
			_ = conn.Close()
		default:
			unused[conn] = struct{}{}
		}
	}

	// A handler starts only after its connection has left StateNew. An HTTP/1 request that
	// arrives from here on gets no handler.
	srv.RegisterOnShutdown(func() {
		lock.Lock()
		defer lock.Unlock()

		ending = true

		for conn := range unused {
			_ = conn.Close()
		}
	})
}

// Run answers on listener until ctx ends, and then drains it. It logs message first.
// It sets srv.ConnState with CloseUnused.
func Run(
	ctx context.Context, log *slog.Logger, listener net.Listener, srv *http.Server, message string,
) error {
	return serve(ctx, log, listener, srv, message, func() error {
		// Running requests can still end, also when the listener has failed.
		drain, cancel := context.WithTimeout(context.WithoutCancel(ctx), Timeout)
		defer cancel()

		return srv.Shutdown(drain)
	})
}

// serve is Run with drain, which ends srv.
func serve(
	ctx context.Context, log *slog.Logger, listener net.Listener, srv *http.Server, message string,
	drain func() error,
) error {
	CloseUnused(srv)

	done := make(chan error, 1)
	go func() { done <- srv.Serve(listener) }()

	log.InfoContext(ctx, message, "address", listener.Addr().String())

	var serveErr error

	select {
	case serveErr = <-done:
	case <-ctx.Done():
	}

	err := drain()

	if serveErr == nil {
		serveErr = <-done
	}

	if !errors.Is(serveErr, http.ErrServerClosed) {
		return fmt.Errorf("serve HTTP: %w", serveErr)
	}

	if err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}

	return nil
}

// Serve answers only /healthz and /readyz, on this port of the computer's own address,
// until ctx ends.
func Serve(ctx context.Context, log *slog.Logger, port uint16) error {
	var lc net.ListenConfig

	listener, err := lc.Listen(ctx, "tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(int(port))))
	if err != nil {
		return fmt.Errorf("listen on port %d: %w", port, err)
	}

	server := Server(Handler(ctx, http.NotFoundHandler(), nil))

	return Run(ctx, log, listener, server, "listening")
}
