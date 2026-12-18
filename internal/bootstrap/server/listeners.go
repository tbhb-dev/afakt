// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
)

type endpoint struct {
	network, address string
	handler          http.Handler
}

func serveAll(
	ctx context.Context,
	log *slog.Logger,
	endpoints []endpoint,
	checks httpapi.Checks,
) error {
	var lc net.ListenConfig

	listeners := make([]net.Listener, 0, len(endpoints))
	for _, target := range endpoints {
		listener, err := lc.Listen(ctx, target.network, target.address)
		if err != nil {
			for _, opened := range listeners {
				_ = opened.Close()
			}

			return fmt.Errorf("listen on %s: %w", target.address, err)
		}

		listeners = append(listeners, listener)
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	done := make(chan error, len(listeners))
	for i, listener := range listeners {
		go func() {
			done <- httpapi.ServeListener(ctx, log, listener, endpoints[i].handler, checks)
		}()
	}

	var result error
	for range listeners {
		result = errors.Join(result, <-done)

		cancel()
	}

	return result
}
