// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyproc"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

var _ error = syscall.Errno(0)

func localSocket(ctx context.Context, t *testing.T, name string) net.Listener {
	t.Helper()

	// Keep the Unix socket path short under Bazel's long test temporary paths.
	dir, err := os.MkdirTemp("/tmp", "afakt-")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	listener, err := new(net.ListenConfig).Listen(ctx, "unix", filepath.Join(dir, name))
	if err != nil || listener == nil {
		t.Fatal(err)

		return nil
	}

	t.Cleanup(func() { _ = listener.Close() })

	return listener
}

func dialPort(ctx context.Context, port net.Listener) (net.Conn, error) {
	conn, err := new(net.Dialer).DialContext(ctx, "unix", port.Addr().String())

	return conn, errors.Join(err)
}

// mustDial connects to port, and says text there.
func mustDial(ctx context.Context, t *testing.T, port net.Listener, text string) {
	t.Helper()

	conn, err := dialPort(ctx, port)
	if err != nil || conn == nil {
		panic(err) // nilaway doesn't know that t.Fatal ends the test.
	}

	t.Cleanup(func() { _ = conn.Close() })

	_, err = io.WriteString(conn, text)
	if err != nil {
		t.Fatal(err)
	}
}

// Safety: each connection goes to the proxy with its bytes unread, at most one in guestEvery, and none after the port
// has closed. Liveness: the port passes more than the first one.
func TestThePortPassesEachConnectionUnread(t *testing.T) {
	t.Parallel()
	needsUnixPaths(t)

	ctx, cancel := context.WithTimeout(t.Context(), testLimit)
	defer cancel()

	listener := localSocket(ctx, t, "guest")
	if listener == nil {
		panic("no socket") // nilaway doesn't know that localSocket never returns nil.
	}

	sender, passed := passedPair(t)

	for _, text := range []string{"one", "two", "six"} {
		mustDial(ctx, t, listener, text)
	}

	port := openPort(ctx, listener, testLimit)
	defer port.close()

	first, err := port.accept()
	if err != nil {
		t.Fatal(err)
	}

	began := time.Now()

	port.pass(first, sender)

	for _, want := range []string{"one", "two", "six"} {
		received(t, passed, want)
	}

	if took := time.Since(began); took < 2*guestEvery {
		t.Errorf("three connections went to the proxy within %s", took)
	}

	closed(ctx, t, port, passed, listener)
}

// closed fails the test unless the closed port takes no connection, and the proxy is told that no more come.
func closed(ctx context.Context, t *testing.T, port *guestPort, passed, listener net.Listener) {
	t.Helper()
	port.close()

	// Linux resets the socket, and doesn't end it, if the port closed before it read the last receipt.
	_, err := passed.Accept()
	if !errors.Is(err, io.EOF) && !errors.Is(err, syscall.ECONNRESET) {
		t.Errorf("after the port closed, the proxy got %v", err)
	}

	_, err = dialPort(ctx, listener)
	if err == nil {
		t.Error("the port still takes connections")
	}
}

// received takes the next connection that was passed on, and reads want from it.
func received(t *testing.T, passed net.Listener, want string) {
	t.Helper()

	conn, err := passed.Accept()
	if err != nil || conn == nil {
		panic(err)
	}

	defer func() { _ = conn.Close() }()

	got := make([]byte, len(want))

	_, err = io.ReadFull(conn, got)
	if err != nil || string(got) != want {
		t.Fatalf("got %q, %v; want %q", got, err, want)
	}
}

// Liveness: a workload proxy that takes no connection doesn't keep the port from closing.
func TestThePortClosesWithoutAReceipt(t *testing.T) {
	t.Parallel()
	needsUnixPaths(t)

	ctx, cancel := context.WithTimeout(t.Context(), testLimit)
	defer cancel()

	listener := localSocket(ctx, t, "guest")
	if listener == nil {
		panic("no socket") // nilaway doesn't know that localSocket never returns nil.
	}

	mustDial(ctx, t, listener, "one")

	sender, _ := passedPair(t)

	port := openPort(ctx, listener, testLimit)

	first, err := port.accept()
	if err != nil {
		t.Fatal(err)
	}

	port.pass(first, sender)

	done := make(chan struct{})

	go func() {
		port.close()
		close(done)
	}()

	select {
	case <-done:
	case <-ctx.Done():
		t.Error("the port still waits for the workload proxy")
	}
}

// Safety: the guest's connection gets closed when the boot ends before the handover, and when it ends during it. The
// proxy of the second never takes the connection, so the race detector sees a close that doesn't wait for the handover.
func TestABootThatFailsClosesTheGuestsConnection(t *testing.T) {
	t.Parallel()

	for name, broken := range map[string]struct {
		proxy func(*world)
		want  error
		boots bool // Nothing of a guest exists before the machine boots.
	}{
		"before the handover": {
			func(fixture *world) { fixture.supervisor.Proxy = fixture.dir + "/absent" }, os.ErrNotExist, false,
		},
		"during the handover": {func(*world) {}, vmprovider.ErrDisconnected, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			ctx, fixture := newBrokenWorld(t, "never-signed-in")
			fixture.silent = true
			broken.proxy(fixture)

			instance := fixture.instance(ctx, http.StatusOK)
			listener, booted := guestOf(t, instance), false
			instance.PowerOn = func() (net.Listener, error) {
				booted = true

				return listener, nil
			}

			guest, err := dialPort(ctx, listener)
			if err != nil || guest == nil {
				panic(err) // nilaway doesn't know that t.Fatal ends the test.
			}

			t.Cleanup(func() { _ = guest.Close() })

			session, err := fixture.supervisor.Supervise(ctx, instance)
			if session != nil || !errors.Is(err, broken.want) {
				t.Fatalf("got %v", err)
			}

			if booted != broken.boots {
				t.Fatalf("the machine booted: %v", booted)
			}

			if booted {
				guestConnectionCloses(t, guest)
			}
		})
	}
}

// guestConnectionCloses fails the test unless the supervisor and its proxy close the other end of conn.
func guestConnectionCloses(t *testing.T, conn net.Conn) {
	t.Helper()

	err := conn.SetReadDeadline(time.Now().Add(testLimit))
	if err != nil {
		t.Fatal(err)
	}

	_, err = conn.Read(make([]byte, 1))
	if !errors.Is(err, io.EOF) && !errors.Is(err, syscall.ECONNRESET) {
		t.Errorf("the guest's connection is still open: %v", err)
	}
}

// Safety: a boot without a connection of its guest fails once the port's time is over, and the port is closed.
func TestNoGuestWithinTheLimit(t *testing.T) {
	t.Parallel()

	ctx, fixture := newWorld(t, realProxy)
	fixture.silent = true
	fixture.supervisor.SignInLimit = 100 * time.Millisecond

	instance := fixture.instance(ctx, 200)

	session, err := fixture.supervisor.Supervise(ctx, instance)
	if session != nil || !errors.Is(err, errNoSignIn) {
		t.Fatalf("got %v", err)
	}

	_, err = dialPort(ctx, guestOf(t, instance))
	if err == nil {
		t.Error("the port still takes connections")
	}
}

// Liveness: a stray connection doesn't cost the boot. Safety: once the proxy reports the sign-in, the port is closed.
func TestThePortClosesAtTheSignIn(t *testing.T) {
	t.Parallel()

	ctx, fixture := newWorld(t, realProxy)
	fixture.stray = true

	instance := fixture.instance(ctx, 200)

	var open error

	// Supervise closes the listener when it returns, so look before that.
	asked := false
	instance.SignedIn = func() {
		asked = true
		_, open = dialPort(ctx, guestOf(t, instance))
	}

	session, err := fixture.supervisor.Supervise(ctx, instance)
	if err != nil || session == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(session.Close)

	if !asked || open == nil {
		t.Error("the port still takes connections after the sign-in")
	}
}

// passedPair is the supervisor's end of the proxy's socket for the guest's connections, and what arrives at the other.
func passedPair(t *testing.T) (*proxyproc.Guests, net.Listener) {
	t.Helper()

	listener := localSocket(t.Context(), t, "pass")
	if listener == nil {
		panic("no socket") // nilaway doesn't know that localSocket never returns nil.
	}

	sender, err := dialPort(t.Context(), listener)
	if err != nil || sender == nil {
		panic(err) // nilaway doesn't know that t.Fatal ends the test.
	}

	from, err := listener.Accept()
	if err != nil || from == nil {
		panic(err)
	}

	passed, err := sockets.Passed(from)
	if err != nil || passed == nil {
		panic(err)
	}

	t.Cleanup(func() { _ = passed.Close() })

	return &proxyproc.Guests{Conn: sender}, passed
}
