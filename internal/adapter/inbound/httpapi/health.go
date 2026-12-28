// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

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
	"time"
)

const (
	timeout = 5 * time.Second
	maxBody = 25 << 20
)

// Serve exposes the service probes until cancellation and drains active requests.
func Serve(ctx context.Context, log *slog.Logger, port uint16) error {
	var lc net.ListenConfig

	listener, err := lc.Listen(ctx, "tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(int(port))))
	if err != nil {
		return fmt.Errorf("listen on port %d: %w", port, err)
	}

	return ServeListener(ctx, log, listener, http.NewServeMux(), nil)
}

// Router takes the routes of a listener. An *http.ServeMux is one.
type Router interface {
	Handle(pattern string, handler http.Handler)
	HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request))
}

// listedMux is a ServeMux that also adds the pattern of each route to list.
type listedMux struct {
	*http.ServeMux

	list *[]string
}

func (m listedMux) Handle(pattern string, handler http.Handler) {
	*m.list = append(*m.list, pattern)
	m.ServeMux.Handle(pattern, handler)
}

func (m listedMux) HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request)) {
	m.Handle(pattern, http.HandlerFunc(handler))
}

// RegisterAPI exposes the control room API alongside the service probes.
func RegisterAPI(ctx context.Context, mux Router, checks Checks) {
	mux.Handle("GET /api/v1/health", HealthRoute(ctx, checks))
}

// HealthRoute answers GET /api/v1/health, on each listener that has the route.
func HealthRoute(ctx context.Context, checks Checks) http.Handler {
	if len(checks) > 0 {
		return checks.Health(ctx, http.StatusOK)
	}

	return jsonResponse(`{"status":"ok"}`)
}

// probes adds the routes that every listener of ServeListener has.
func probes(ctx context.Context, mux Router, checks Checks) {
	mux.HandleFunc(
		"GET /healthz",
		jsonResponse(fmt.Sprintf(`{"status":"ok","pid":%d}`, os.Getpid())),
	)
	mux.HandleFunc("GET /readyz", checks.Health(ctx, http.StatusServiceUnavailable))
}

func jsonResponse(body string) http.HandlerFunc {
	return func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(body))
	}
}

// ServeListener drains the listener when the service stops.
func ServeListener(
	ctx context.Context,
	log *slog.Logger,
	listener net.Listener,
	handler http.Handler,
	checks Checks,
) error {
	mux := http.NewServeMux()
	mux.Handle("/", handler)
	probes(ctx, mux, checks)

	srv := httpServer(mux)
	srv.ConnContext = withCaller

	return serve(ctx, log, listener, srv, "listening")
}

// httpServer returns a server with the limits of every listener here.
func httpServer(handler http.Handler) *http.Server {
	return &http.Server{ //nolint:exhaustruct_v5 // Use net/http defaults for optional hooks.
		Handler:           http.MaxBytesHandler(handler, maxBody),
		ReadHeaderTimeout: timeout,
		ReadTimeout:       timeout,
		WriteTimeout:      timeout,
		IdleTimeout:       timeout,
	}
}

// serve answers on listener until ctx ends, and then drains it. It logs message first.
func serve(
	ctx context.Context, log *slog.Logger, listener net.Listener, srv *http.Server, message string,
) error {
	done := make(chan error, 1)
	go func() { done <- srv.Serve(listener) }()

	log.InfoContext(ctx, message, "address", listener.Addr().String())

	var serveErr error

	select {
	case serveErr = <-done:
	case <-ctx.Done():
	}

	// Running requests can still end, also when the listener has failed.
	drain, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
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
