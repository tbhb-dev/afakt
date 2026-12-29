// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"context"
	"log/slog"
	"net"
	"net/http"

	"go.tbhb.dev/afakt/internal/adapter/inbound/health"
)

// RegisterAPI exposes the health of the control room API.
func RegisterAPI(ctx context.Context, mux *http.ServeMux, checks health.Checks) {
	if len(checks) > 0 {
		mux.HandleFunc("GET /api/v1/health", checks.Health(ctx, http.StatusOK))

		return
	}

	mux.HandleFunc("GET /api/v1/health", func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"status":"ok"}`))
	})
}

// ServeListener answers the probes and handler on listener, and drains it when the
// service stops.
func ServeListener(
	ctx context.Context,
	log *slog.Logger,
	listener net.Listener,
	handler http.Handler,
	checks health.Checks,
) error {
	srv := health.Server(health.Handler(ctx, handler, checks))
	srv.ConnContext = withCaller

	return health.Run(ctx, log, listener, srv, "listening")
}
