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
	"os"
	"path/filepath"
	"sync"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/adapter/outbound/serverfiles"
	"go.tbhb.dev/afakt/internal/config"
	sockets "go.tbhb.dev/afakt/internal/driver/sockets/host"
)

const unixNetwork = "unix"

type endpoint struct {
	network, address string
	handler          http.Handler
}

// listen adds a socket to files, because someone can delete it while the server runs.
func (e endpoint) listen(ctx context.Context, files *serverfiles.Files) (net.Listener, error) {
	if e.network == unixNetwork {
		listener, err := sockets.New().Listen(ctx, e.address)
		if err != nil {
			return nil, errors.Join(err)
		}

		err = files.Add(serverfiles.Socket, e.address)
		if err != nil {
			return nil, errors.Join(err, listener.Close())
		}

		return listener, nil
	}

	var lc net.ListenConfig

	return lc.Listen(ctx, e.network, e.address) //nolint:wrapcheck // The caller adds the address.
}

// prepareSocketFolder makes afakt's own folder private when the socket is in it.
// It leaves any other folder alone, such as /tmp.
func prepareSocketFolder(ctx context.Context, log *slog.Logger, cfg config.Config) error {
	if filepath.Dir(cfg.Server.Socket) != filepath.Clean(cfg.Folders.Runtime) {
		return nil
	}

	return prepareFolder(ctx, log, "socket", cfg.Folders.Runtime)
}

// prepareFolder makes one of the server's folders private, and warns when that
// changed its permissions. The warning names the folder by its use, because logs don't
// contain paths.
func prepareFolder(ctx context.Context, log *slog.Logger, use, path string) error {
	before, _ := os.Lstat(path)

	err := config.PrepareDirectory(path)
	if err != nil {
		return err //nolint:wrapcheck // Has the path.
	}

	after, _ := os.Lstat(path)
	if before != nil && after != nil && before.Mode() != after.Mode() {
		log.WarnContext(ctx, "changed a folder's permissions", "folder", use,
			"before", before.Mode().String(), "after", after.Mode().String())
	}

	return nil
}

func serveAll(
	ctx context.Context,
	log *slog.Logger,
	endpoints []endpoint,
	checks httpapi.Checks,
	files *serverfiles.Files,
) error {
	listeners := make([]net.Listener, 0, len(endpoints))
	for _, target := range endpoints {
		listener, err := target.listen(ctx, files)
		if err != nil {
			for _, opened := range listeners {
				_ = opened.Close()
			}

			return fmt.Errorf("listen on %s: %w", target.address, err)
		}

		listeners = append(listeners, listener)
	}

	var watching sync.WaitGroup
	defer watching.Wait() // After cancel, so that it logs nothing after the server's end.

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	watching.Go(func() { files.Watch(ctx, lockCheckInterval) })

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
