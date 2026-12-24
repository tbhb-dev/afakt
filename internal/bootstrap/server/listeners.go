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
	"path/filepath"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/config"
)

const unixNetwork = "unix"

type endpoint struct {
	network, address string
	handler          http.Handler
}

func (e endpoint) listen(ctx context.Context) (net.Listener, error) {
	if e.network == unixNetwork {
		return listenSocket(ctx, e.address)
	}

	var lc net.ListenConfig

	return lc.Listen(ctx, e.network, e.address) //nolint:wrapcheck // The caller adds the address.
}

// socketEndpoint prepares afakt's own folder when the socket is in it. It leaves
// any other folder alone, such as /tmp.
func socketEndpoint(cfg config.Config, handler http.Handler) (endpoint, error) {
	socket := cfg.Server.Socket

	if filepath.Dir(socket) == filepath.Clean(cfg.Folders.Runtime) {
		err := config.PrepareDirectory(cfg.Folders.Runtime)
		if err != nil {
			return endpoint{}, fmt.Errorf("prepare the socket's folder: %w", err)
		}
	}

	return endpoint{unixNetwork, socket, handler}, nil
}

func serveAll(
	ctx context.Context,
	log *slog.Logger,
	endpoints []endpoint,
	checks httpapi.Checks,
) error {
	listeners := make([]net.Listener, 0, len(endpoints))
	for _, target := range endpoints {
		listener, err := target.listen(ctx)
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
