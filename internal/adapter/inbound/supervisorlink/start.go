// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisorlink

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"strings"

	"go.tbhb.dev/afakt/internal/app/workers"
	"go.tbhb.dev/afakt/internal/driver/folders"
	"go.tbhb.dev/afakt/internal/support/health"
)

var errAPISocket = errors.New("server.socket has the same path")

// Options say where and how Start listens. The server that starts it supplies the parts
// that other adapters own, so that this package imports none of them.
type Options struct {
	// Enabled means that the server allows Unix sockets and has a path for this one.
	Enabled bool
	// Path is the socket for supervisors, and API the one of the server's own API.
	Path, API string
	// Key names the socket's check in Checks and in the files that Add and Present track.
	Key string
	// Validate refuses a Path that can't be the socket. It creates nothing.
	Validate func(path string) error
	// Own says whether a connection comes from the user that runs the server.
	Own func(net.Conn) bool
	// Listen opens the socket.
	Listen func(ctx context.Context, path string) (net.Listener, error)
	// Add takes the socket as a file that has to stay in place, and Present asks for that.
	Add     func(key, path string) error
	Present func(ctx context.Context, keys ...string) bool
	// Count wraps a handler to count the requests that it answers, and to refuse new ones
	// once the server has drained.
	Count func(http.Handler) http.Handler
	// Checks gets the socket's readiness check, which is false until the socket is open
	// and tracked.
	Checks map[string]func(context.Context) bool
	// Repositories has the repositories of the launches that wait for a worker.
	Repositories Repositories
	// Reports is nil without the database lock, and Outputs and Inputs are too.
	Reports *workers.Service
	Outputs Outputs
	Inputs  Inputs
	// AdmitReport checks the same admission as Count without delaying a restart.
	AdmitReport func() bool
	// Stop ends this listener with the server's other ones. Without it, it ends alone.
	Stop *health.Stop
}

// counting wraps a handler in Count, if there is one.
func (o Options) counting(handler http.Handler) http.Handler {
	if o.Count == nil {
		return handler
	}

	return o.Count(handler)
}

// counted counts each model request until its answer ends, and refuses it as count does.
type counted struct {
	Gateway

	count func(http.Handler) http.Handler
}

func (c counted) Serve(
	ctx context.Context, writer http.ResponseWriter, message io.Reader, workloadID, profile string,
) {
	c.count(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		c.Gateway.Serve(ctx, writer, message, workloadID, profile)
	})).ServeHTTP(writer, new(http.Request)) // Count only passes the request on.
}

// Start listens for this user's supervisors until ctx ends. The function it returns
// stops the listener and waits for open requests, and its error says that one still ran at
// the limit. If the socket doesn't open or can't be identified, Start logs a warning and
// the check stays false.
func Start(ctx context.Context, log *slog.Logger, opts Options, gateway Gateway) func() error {
	nothing := func() error { return nil }

	if !opts.Enabled {
		if opts.Path == "" {
			log.WarnContext(ctx, "no absolute path for link.sock")
		}

		return nothing
	}

	// Present returns true for a check with no file, so false comes first.
	opts.Checks[opts.Key] = func(context.Context) bool { return false }

	listener, err := listen(ctx, opts)
	if err == nil {
		err = opts.Add(opts.Key, opts.Path)
		if err != nil {
			err = errors.Join(err, listener.Close())
		}
	}

	// ast-grep-ignore: fault-handling-002 -- /readyz reports it. See the fault model-socket-missing.
	if err != nil {
		log.WarnContext(ctx, "could not open link.sock", "error", err)

		return nothing
	}

	opts.Checks[opts.Key] = func(context.Context) bool { return opts.Present(ctx, opts.Key) }

	if gateway != nil {
		gateway = counted{gateway, opts.Count}
	}

	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})

	var cut error

	go func() {
		defer close(done)

		err := Serve(ctx, log, listener, opts, gateway)
		// ast-grep-ignore: fault-handling-002 -- The server works without it. See the fault model-socket-missing.
		if err != nil {
			log.WarnContext(ctx, "stopped listening on link.sock", "error", err)
		}

		// Only a requested stop that cut a request fails the server's stop.
		if ctx.Err() != nil && errors.Is(err, context.DeadlineExceeded) {
			cut = fmt.Errorf("stop serving on link.sock: %w", err)
		}
	}()

	return func() error { cancel(); <-done; return cut }
}

func listen(ctx context.Context, opts Options) (net.Listener, error) {
	// A Mac's file system usually ignores case.
	if strings.EqualFold(filepath.Clean(opts.API), opts.Path) {
		return nil, errAPISocket
	}

	err := opts.Validate(opts.Path)
	if err != nil {
		return nil, errors.Join(err)
	}

	err = folders.PrepareDirectory(filepath.Dir(opts.Path))
	if err != nil {
		return nil, errors.Join(err)
	}

	listener, err := opts.Listen(ctx, opts.Path)

	return listener, errors.Join(err)
}
