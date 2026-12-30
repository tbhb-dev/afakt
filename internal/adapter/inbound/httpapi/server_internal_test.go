// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/ownership"
	"go.tbhb.dev/afakt/internal/driver/sockets"
)

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

// unwatched has no files to watch.
type unwatched struct{ Files }

func (unwatched) Watch(service context.Context, _ time.Duration) { <-service.Done() }

// Safety: an address where something answers is taken, and one with a closed port isn't.
func TestListenUnanswered(t *testing.T) {
	t.Parallel()

	other, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)

		return
	}

	address := other.Addr().String()
	_, taken := listenUnanswered(t.Context(), "tcp", address)
	closed := other.Close()

	free, err := listenUnanswered(t.Context(), "tcp", address)
	if err == nil {
		err = free.Close()
	}

	if !errors.Is(taken, syscall.EADDRINUSE) || closed != nil || err != nil ||
		taken.Error() != "something answers there already: address already in use" {
		t.Error(taken, closed, err)
	}
}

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
func TestKeptSocketWords(t *testing.T) {
	t.Parallel()

	want := "nothing answers on this socket, but afakt deletes only yours, in a folder of yours " +
		"with mode 0700: check that no server uses it, then delete it"
	if got := explain(sockets.ErrKept).Error(); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestSocketOfRunningServer(t *testing.T) {
	t.Chdir(t.TempDir()) // A socket's path has little room, and a relative one is short.

	other, err := net.ListenUnix("unix", &net.UnixAddr{Name: "s", Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = other.Close() })

	server := new(Server)
	server.Host, server.Socket, server.Runtime = "127.0.0.1", "s", "."

	_, err = server.listen(t.Context(), slog.New(slog.DiscardHandler))
	if !errors.Is(err, ownership.ErrServerRunning) {
		t.Fatalf("another error than for a server's lock: %v", err)
	}

	want := "listen on s: server-already-running: a program answers on this socket"
	if err.Error() != want {
		t.Errorf("got %v, want %s", err, want)
	}
}
