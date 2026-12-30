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
	"syscall"
	"time"

	"go.tbhb.dev/afakt/internal/support/health"
)

// listenUnanswered listens on address unless something answers there within a second.
// macOS lets a server listen on 127.0.0.1 beside a program that listens on all addresses,
// and then gives the server that program's requests.
//
//nolint:forbidigo // A probe of a local address, limited to one second.
func listenUnanswered(ctx context.Context, network, address string) (net.Listener, error) {
	dialer := new(net.Dialer)
	dialer.Timeout = time.Second

	conn, err := dialer.DialContext(ctx, network, address)
	if err == nil {
		err = fmt.Errorf("something answers there already: %w", syscall.EADDRINUSE)

		return nil, errors.Join(err, conn.Close())
	}

	return new(net.ListenConfig).Listen(ctx, network, address)
}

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
