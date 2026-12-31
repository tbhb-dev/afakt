// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
	"go.tbhb.dev/afakt/internal/platform/privatefolder"
)

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

// listen opens every listener of opts or none.
func listen(ctx context.Context, log *slog.Logger, opts Options) ([]net.Listener, error) {
	err := prepareFolder(ctx, log, opts)
	if err != nil {
		return nil, err
	}

	var listeners []net.Listener

	for _, address := range opts.Addresses {
		listener, err := listenUnanswered(ctx, "tcp", address)
		if err != nil {
			if opts.PortAdvice != "" && errors.Is(err, syscall.EADDRINUSE) {
				err = fmt.Errorf("listen on %s: %w; if the port is taken, %s",
					address, err, opts.PortAdvice)
			} else {
				err = fmt.Errorf("listen on %s: %w", address, err)
			}

			return nil, errors.Join(err, closeAll(listeners))
		}

		listeners = append(listeners, listener)
	}

	if opts.Socket != "" {
		listener, err := listenSocket(ctx, opts.Socket)
		if err != nil {
			err = fmt.Errorf("listen on %s: %w", opts.Socket, explain(err))

			return nil, errors.Join(err, closeAll(listeners))
		}

		listeners = append(listeners, listener)
	}

	return listeners, nil
}

// listenSocket listens on the Unix socket at path, in a folder that keeps others from it.
func listenSocket(ctx context.Context, path string) (net.Listener, error) {
	// Where the folder is the whole check, as on Windows, any other access list than the one of
	// a folder that prepareFolder creates stops the start. Nothing here changes the folder.
	err := sockets.CheckFolder(filepath.Dir(path))
	if err != nil {
		return nil, err
	}

	return sockets.Listen(ctx, path)
}

func closeAll(listeners []net.Listener) error {
	var result error
	for _, listener := range listeners {
		result = errors.Join(result, listener.Close())
	}

	return result
}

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

// explain adds what a socket that the server can't take means to the person who starts it.
func explain(err error) error {
	switch {
	case errors.Is(err, sockets.ErrInUse):
		return fmt.Errorf("another server runs: %w", err)
	case errors.Is(err, sockets.ErrKept):
		return fmt.Errorf("%w: check that no server uses it, then delete it", err)
	default:
		return err
	}
}

// prepareFolder makes afakt's own folder private when the socket is in it. It leaves any
// other folder alone, such as /tmp. Windows makes only a folder that it creates private, so
// listenSocket reads the access list back.
func prepareFolder(ctx context.Context, log *slog.Logger, opts Options) error {
	if opts.Socket == "" || opts.Runtime == "" ||
		filepath.Dir(opts.Socket) != filepath.Clean(opts.Runtime) {
		return nil
	}

	return privatefolder.Prepare(ctx, log, opts.Runtime, "socket")
}

// closeUnused makes srv.Shutdown close each connection that hasn't sent a request.
// Without it, Shutdown waits for such a connection until it's more than 5 seconds old, which
// can be longer than its limit. It takes srv.ConnState, so call it before srv serves.
func closeUnused(srv *http.Server) {
	var (
		lock   sync.Mutex
		ending bool
		unused = map[net.Conn]struct{}{}
	)

	srv.ConnState = func(conn net.Conn, state http.ConnState) {
		lock.Lock()
		defer lock.Unlock()

		switch {
		case state != http.StateNew:
			delete(unused, conn)
		case ending: // It was accepted as the listener closed.
			_ = conn.Close()
		default:
			unused[conn] = struct{}{}
		}
	}

	// A handler starts only after its connection has left StateNew. An HTTP/1 request that
	// arrives from here on gets no handler.
	srv.RegisterOnShutdown(func() {
		lock.Lock()
		defer lock.Unlock()

		ending = true

		for conn := range unused {
			_ = conn.Close()
		}
	})
}
