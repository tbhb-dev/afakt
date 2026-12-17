// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"
)

const timeout = 5 * time.Second

// Serve exposes the service probes until cancellation and drains active requests.
func Serve(ctx context.Context, log *slog.Logger, port uint16) error {
	return serve(ctx, log, port, http.NewServeMux(), 0)
}

// ServeAPI exposes the control room API alongside the service probes.
func ServeAPI(ctx context.Context, log *slog.Logger, port uint16, traces http.Handler) error {
	mux := http.NewServeMux()
	mux.Handle("POST /v1/traces", traces)
	mux.HandleFunc("GET /api/v1/version", jsonResponse(`{"version":"v1"}`))
	mux.HandleFunc("GET /api/v1/health", jsonResponse(`{"status":"ok"}`))

	const maxTraceBytes = 1 << 20

	return serve(ctx, log, port, mux, maxTraceBytes)
}

func jsonResponse(body string) http.HandlerFunc {
	return func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(body))
	}
}

func serve(
	ctx context.Context,
	log *slog.Logger,
	port uint16,
	mux *http.ServeMux,
	maxBytes int64,
) error {
	var lc net.ListenConfig

	listener, err := lc.Listen(ctx, "tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(int(port))))
	if err != nil {
		return fmt.Errorf("listen on port %d: %w", port, err)
	}

	mux.HandleFunc(
		"GET /healthz",
		func(writer http.ResponseWriter, _ *http.Request) { writer.WriteHeader(http.StatusOK) },
	)
	mux.HandleFunc("GET /readyz", func(writer http.ResponseWriter, _ *http.Request) {
		if ctx.Err() != nil {
			writer.WriteHeader(http.StatusServiceUnavailable)

			return
		}

		writer.WriteHeader(http.StatusOK)
	})
	srv := &http.Server{ //nolint:exhaustruct_v5 // Use net/http defaults for optional hooks.
		Handler:           http.MaxBytesHandler(mux, maxBytes),
		ReadHeaderTimeout: timeout,
		ReadTimeout:       timeout,
		WriteTimeout:      timeout,
		IdleTimeout:       timeout,
	}

	done := make(chan error, 1)
	go func() { done <- srv.Serve(listener) }()

	log.InfoContext(ctx, "listening", "port", port, "address", listener.Addr().String())

	select {
	case err := <-done:
		return fmt.Errorf("serve HTTP: %w", err)
	case <-ctx.Done():
	}

	drain, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	defer cancel()

	err = srv.Shutdown(drain)

	serveErr := <-done
	if !errors.Is(serveErr, http.ErrServerClosed) {
		return fmt.Errorf("serve HTTP: %w", serveErr)
	}

	if err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}

	return nil
}
