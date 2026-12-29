// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"context"
	"encoding/json/v2"
	"log/slog"
	"net"
	"net/http"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/support/health"
)

// RegisterAPI exposes the health of the control room API.
func RegisterAPI(ctx context.Context, mux *http.ServeMux, checks health.Checks) {
	mux.HandleFunc("GET /api/v1/health", checks.Health(ctx, http.StatusOK))
}

// web returns the handler of the web UI's listeners. Its routes have no check of the
// socket's user around them, and it reuses the answer about health.
func (s *Server) web(ctx context.Context) http.Handler {
	return s.Web(s.Checks.Reused(ctx), version(s.Version))
}

// version answers with the server's version and nothing else.
func version(current string) http.HandlerFunc {
	return func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		// It only fails for a version that isn't UTF-8, and then the answer stays empty.
		body, err := json.Marshal(serverv1.ServerVersion{Version: current})
		if err == nil {
			_, _ = writer.Write(body)
		}
	}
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
