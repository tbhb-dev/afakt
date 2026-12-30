// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"context"
	"log/slog"
	"net"
	"net/http"

	"go.tbhb.dev/afakt/internal/support/health"
)

// serveWebhooks answers POST /webhooks/github on listener with handler, and no other
// route, until ctx ends. Strangers can reach the listener. Its limits are the ones of
// health.Server, and knowledge/engineering/architecture/github-webhooks/receiving.md has
// the design of its own.
func serveWebhooks(
	ctx context.Context, log *slog.Logger, listener net.Listener, handler http.Handler,
) error {
	mux := http.NewServeMux()
	mux.Handle("POST /webhooks/github", handler)

	srv := health.Server(mux)
	srv.DisableGeneralOptionsHandler = true // Otherwise net/http answers OPTIONS * with 200.

	return health.Run(ctx, log, listener, srv, "listening for webhooks")
}
