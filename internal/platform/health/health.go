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

// Handler answers /healthz and /readyz itself, and gives every other request to handler.
// /healthz answers from the checks of liveness. /readyz answers from those of readiness,
// and isn't ready once service ends. Add every check first: it takes the checks that are
// there, and fails if two have one name. Without checks, checks can be nil.
func Handler(
	service context.Context, handler http.Handler, checks *Checklist,
) (http.Handler, error) {
	if checks == nil {
		checks = new(Checklist)
	}

	err := errors.Join(checks.twice...)
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	mux.Handle("/", handler)
	// A program that stops is still alive, so these checks don't end with service.
	mux.HandleFunc("GET /healthz", healthz(reused(context.WithoutCancel(service), checks.live)))
	mux.HandleFunc("GET /readyz", readyz(service, reused(service, checks.ready)))

	return mux, nil
}

// healthz answers with the program's process ID, and with the status 503 when a check of
// liveness fails.
func healthz(live ask) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		states, answered := live(request.Context())
		if !answered {
			return
		}

		writer.Header().Set("Content-Type", "application/json")

		status := "ok"
		if !passed(states) {
			status = "failed"

			writer.WriteHeader(http.StatusServiceUnavailable)
		}

		_, _ = fmt.Fprintf(writer, `{"status":%q,"pid":%d}`, status, os.Getpid())
	}
}

// readyz reports each check of readiness. It answers with the status 503 when one fails,
// or when the service stops.
func readyz(service context.Context, ready ask) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		//nolint:contextcheck // A run of checks outlasts its probe.
		states, answered := ready(request.Context())
		if !answered {
			return
		}

		writer.Header().Set("Content-Type", "application/json")

		if service.Err() != nil || !passed(states) {
			writer.WriteHeader(http.StatusServiceUnavailable)
		}

		if len(states) > 0 {
			body, _ := json.Marshal(states) //nolint:errchkjson // Only string keys and booleans.
			_, _ = writer.Write(body)
		}
	}
}

// passed says whether every check did.
func passed(states map[string]bool) bool {
	for _, state := range states {
		if !state {
			return false
		}
	}

	return true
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
	CloseUnused(srv)

	done := make(chan error, 1)
	go func() { done <- srv.Serve(listener) }()

	log.InfoContext(ctx, message, "address", listener.Addr().String())

	var serveErr error

	select {
	case serveErr = <-done:
	case <-ctx.Done():
	}

	// Running requests can still end, also when the listener has failed.
	drain, cancel := context.WithTimeout(context.WithoutCancel(ctx), Timeout)
	defer cancel()

	err := srv.Shutdown(drain)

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
// until ctx ends. It takes checks as [Handler] does, and doesn't listen if it refuses
// them.
func Serve(ctx context.Context, log *slog.Logger, port uint16, checks *Checklist) error {
	handler, err := Handler(ctx, http.NotFoundHandler(), checks)
	if err != nil {
		return err
	}

	var lc net.ListenConfig

	listener, err := lc.Listen(ctx, "tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(int(port))))
	if err != nil {
		return fmt.Errorf("listen on port %d: %w", port, err)
	}

	return Run(ctx, log, listener, Server(handler), "listening")
}
