// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package webhook

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"time"

	"golang.org/x/net/netutil"

	"go.tbhb.dev/afakt/internal/platform/health"
)

// The limits of the webhook's listener, which strangers can reach. The design is
// knowledge/engineering/architecture/github-webhooks/receiving.md.
const (
	maxConnections = 100
	// net/http reads 4096 bytes more than MaxHeaderBytes, so this allows a header of 16 KiB.
	maxHeader  = 12 << 10
	headerTime = 2 * time.Second
	bodyTime   = 3 * time.Second
)

// Serve answers POST /webhooks/github on listener with handler, and no other route, until
// ctx ends. It then takes no new connections, waits for the open ones, and closes what's
// left.
func Serve(
	ctx context.Context, log *slog.Logger, listener net.Listener, handler http.Handler,
) error {
	mux := http.NewServeMux()
	mux.Handle("POST /webhooks/github", handler)

	srv := new(http.Server) // Not health.Server, which has the limits of the other listeners.
	srv.Handler, srv.MaxHeaderBytes = limitBodyTime(mux), maxHeader
	srv.ReadHeaderTimeout, srv.ReadTimeout = headerTime, health.Timeout
	srv.WriteTimeout, srv.IdleTimeout = health.Timeout, health.Timeout
	srv.DisableGeneralOptionsHandler = true // Otherwise net/http answers OPTIONS * with 200.

	defer func() { _ = srv.Close() }() // What the drain left.

	return health.Run(ctx, log, netutil.LimitListener(listener, maxConnections), srv,
		"listening for webhooks")
}

// limitBodyTime gives the body of each request bodyTime to arrive.
func limitBodyTime(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		// Without a body, net/http already reads, and a deadline would cancel the context.
		if request.Body != http.NoBody {
			// Every connection takes a deadline, and ReadTimeout ends a read without this one.
			_ = http.NewResponseController(writer).SetReadDeadline(time.Now().Add(bodyTime))
		}

		next.ServeHTTP(writer, request)
	})
}
