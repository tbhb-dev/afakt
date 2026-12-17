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
	var lc net.ListenConfig

	listener, err := lc.Listen(ctx, "tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(int(port))))
	if err != nil {
		return fmt.Errorf("listen on port %d: %w", port, err)
	}

	mux := http.NewServeMux()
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
		Handler:           http.MaxBytesHandler(mux, 0),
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
		return fmt.Errorf("serve probes: %w", err)
	case <-ctx.Done():
	}

	drain, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	defer cancel()

	err = srv.Shutdown(drain)

	serveErr := <-done
	if !errors.Is(serveErr, http.ErrServerClosed) {
		return fmt.Errorf("serve probes: %w", serveErr)
	}

	if err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}

	return nil
}
