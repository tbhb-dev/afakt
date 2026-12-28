// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/ownership"
)

// unwatched has no files to watch.
type unwatched struct{ Files }

func (unwatched) Watch(service context.Context, _ time.Duration) { <-service.Done() }

// A listener that fails stops the other one, and its error comes back. Its running
// request ends before that.
func TestFailedListener(t *testing.T) {
	t.Parallel()

	var listen net.ListenConfig

	failed, err := listen.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)

		return
	}

	other, err := listen.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)

		return
	}

	server := new(Server)
	server.Files = unwatched{nil}

	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()

	var (
		dialer net.Dialer
		ended  atomic.Bool
	)

	client, err := dialer.DialContext(ctx, "tcp", failed.Addr().String())
	if err != nil {
		t.Fatal(err)

		return
	}

	_, err = client.Write([]byte("GET / HTTP/1.0\r\n\r\n"))
	if err != nil {
		t.Fatal(err)
	}

	err = server.serveAll(ctx, slog.New(slog.DiscardHandler), []net.Listener{failed, other},
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			_ = failed.Close()

			<-time.After(50 * time.Millisecond)
			ended.Store(true)
		}), nil)
	if !errors.Is(err, net.ErrClosed) || ctx.Err() != nil {
		t.Errorf("got %v, and the other listener stopped in time: %t", err, ctx.Err() == nil)
	}

	if !ended.Load() {
		t.Error("the server ended before its request")
	}

	err = errors.Join(client.Close(), other.Close())
	if !errors.Is(err, net.ErrClosed) {
		t.Errorf("the other listener is still open: %v", err)
	}
}

// The driver knows why the socket isn't free. The person also needs to know what to do,
// and the fault page socket-left-behind has these words.
func TestTakenSocket(t *testing.T) {
	t.Parallel()

	//nolint:usetesting // A test's own folder is too long for a socket.
	folder, err := os.MkdirTemp("/tmp", "afakt")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(folder) })

	path := filepath.Join(folder, "s")

	other, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)

		return
	}

	other.SetUnlinkOnClose(false)

	server := new(Server)
	server.Host, server.Socket = "127.0.0.1", path

	expect := func(want string) error {
		t.Helper()

		_, err := server.listen(t.Context(), slog.New(slog.DiscardHandler))
		if err == nil || err.Error() != "listen on "+path+": "+want {
			t.Errorf("got %v, want %s", err, want)
		}

		return err
	}

	err = expect("server-already-running: a program answers on this socket")
	if !errors.Is(err, ownership.ErrServerRunning) {
		t.Errorf("another error than for a server's lock: %v", err)
	}

	_ = other.Close()

	err = os.Chmod(folder, 0o755) // #nosec G302 -- The server must keep a socket in this folder.
	if err != nil {
		t.Fatal(err)
	}

	_ = expect(
		"nothing answers on this socket, but afakt deletes only yours, in a folder of yours " +
			"with mode 0700: check that no server uses it, then delete it",
	)
}
