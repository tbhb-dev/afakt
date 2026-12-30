// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"time"

	"golang.org/x/net/netutil"

	"go.tbhb.dev/afakt/internal/support/health"
)

// The limits of the webhook's listener, which strangers can reach. The design is
// knowledge/engineering/architecture/github-webhooks/receiving.md.
const (
	webhookConnections = 100
	// net/http reads 4096 bytes more than MaxHeaderBytes, so this allows a header of 16 KiB.
	webhookHeader     = 12 << 10
	webhookHeaderTime = 2 * time.Second
	webhookBodyTime   = 3 * time.Second
)

// serveWebhooks answers POST /webhooks/github on listener with handler, and no other
// route, until ctx ends. Its requests don't count for the drain after SIGHUP, because
// strangers could then keep the server from ending.
func serveWebhooks(
	ctx context.Context, log *slog.Logger, listener net.Listener, handler http.Handler,
) error {
	mux := http.NewServeMux()
	mux.Handle("POST /webhooks/github", handler)

	srv := &http.Server{ //nolint:exhaustruct_v5 // Use net/http defaults for optional hooks.
		Handler:           limitBodyTime(mux),
		ReadHeaderTimeout: webhookHeaderTime,
		ReadTimeout:       health.Timeout,
		WriteTimeout:      health.Timeout,
		IdleTimeout:       health.Timeout,
		MaxHeaderBytes:    webhookHeader,
		// Otherwise net/http answers OPTIONS * with 200 itself.
		DisableGeneralOptionsHandler: true,
	}

	return health.Run(ctx, log, netutil.LimitListener(listener, webhookConnections), srv,
		"listening for webhooks")
}

// limitBodyTime gives the body of each request webhookBodyTime to arrive.
func limitBodyTime(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		// Without a body, net/http already reads, and a deadline would cancel the context.
		if request.Body != http.NoBody {
			// Every connection takes a deadline, and ReadTimeout ends a read without this one.
			_ = http.NewResponseController(writer).SetReadDeadline(time.Now().Add(webhookBodyTime))
		}

		next.ServeHTTP(writer, request)
	})
}
