// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpserver

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders/folderstest"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

// own are the options of a server whose socket is in its own folder.
func own(folder string) Options {
	var opts Options

	opts.Socket, opts.Runtime = filepath.Join(folder, "api.sock"), folder

	return opts
}

// startAndAsk starts a server with opts, asks on its socket, and ends it.
func startAndAsk(t *testing.T, opts Options) reply {
	t.Helper()

	server := newServer(routes(new(atomic.Int32), closedRoute), opts)
	requireOK(t, server.Start(t.Context()))

	ctx, stop := context.WithCancel(t.Context())
	ended := make(chan error, 1)

	go func() { ended <- server.Run(ctx) }()

	got := ask(t, "unix", opts.Socket, closedRoute, body)

	stop()
	requireOK(t, <-ended)

	return got
}

// knows fails unless the server knew the caller of got as this process's user.
func knows(t *testing.T, got reply) {
	t.Helper()

	self, err := sockets.Self()
	requireOK(t, err)

	if got.status != http.StatusOK || !strings.HasPrefix(got.body, "actor="+self+" known=true") {
		t.Errorf("a caller on the socket: %d %q %v", got.status, got.body, got.err)
	}
}

// The server creates its folder for this user alone, knows a caller on its socket there, and
// starts in that folder again.
func TestNewFolder(t *testing.T) {
	t.Parallel()

	folder := filepath.Join(folderstest.Short(t), "new")

	for range 2 {
		knows(t, startAndAsk(t, own(folder)))
	}

	if got, want := folderstest.Rules(t, folder), folderstest.Private(t); got != want {
		t.Errorf("who can open the folder: %s, want %s", got, want)
	}
}

// startRefused fails unless the server doesn't start, says which folder, and leaves the folder's
// rules and the socket's place as they are.
func startRefused(t *testing.T, opts Options) {
	t.Helper()

	folder := filepath.Dir(opts.Socket)
	before := folderstest.Rules(t, folder)

	err := newServer(http.NewServeMux(), opts).Start(t.Context())
	if !errors.Is(err, folderstest.ErrNotPrivate) || !strings.Contains(err.Error(), folder) {
		t.Errorf("a server in %s: %v", folder, err)
	}

	if after := folderstest.Rules(t, folder); after != before {
		t.Errorf("the folder's rules changed from %s to %s", before, after)
	}

	_, err = os.Lstat(opts.Socket)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the socket in %s: %v", folder, err)
	}
}

// Safety: where the access list is the whole check, a changed list stops the start. Elsewhere,
// the server closes its folder again.
func TestChangedFolder(t *testing.T) {
	t.Parallel()

	folder := folderstest.Short(t)
	folderstest.Open(t, folder)

	if folderstest.ListDecides {
		startRefused(t, own(folder))

		return
	}

	knows(t, startAndAsk(t, own(folder)))

	if got, want := folderstest.Rules(t, folder), folderstest.Private(t); got != want {
		t.Errorf("who can open the folder: %s, want %s", got, want)
	}
}

// Safety: the server leaves a folder that isn't its own alone, and where the access list is the
// whole check, it doesn't listen there.
func TestSocketElsewhere(t *testing.T) {
	t.Parallel()

	other := folderstest.Short(t)
	folderstest.Open(t, other)

	opts := own(folderstest.Short(t))
	opts.Socket = filepath.Join(other, "api.sock")

	if folderstest.ListDecides {
		startRefused(t, opts)

		return
	}

	before := folderstest.Rules(t, other)

	knows(t, startAndAsk(t, opts))

	if after := folderstest.Rules(t, other); after != before {
		t.Errorf("the folder's rules changed from %s to %s", before, after)
	}
}
