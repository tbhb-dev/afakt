// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyproc"
)

// The name under which the test binary stands in for a proxy that reads its
// handover and ends, before it says anything.
const silentFixture = "proxy-without-a-message"

var errRecord = errors.New("the server's record can't be written")

// bootStandIn returns what the test binary does under the name that it has, or nil.
func bootStandIn() func() error {
	if filepath.Base(os.Args[0]) == silentFixture {
		return silentStandIn
	}

	return nil
}

func silentStandIn() error {
	_, err := io.Copy(io.Discard, os.Stdin)
	if err != nil {
		return fmt.Errorf("read the handover: %w", err)
	}

	return nil
}

// standIn returns a proxy program that is this test binary under name.
func standIn(name string) func(*testing.T, string) string {
	return func(t *testing.T, dir string) string {
		t.Helper()

		self, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}

		path := filepath.Join(dir, name)

		err = os.Symlink(self, path)
		if err != nil {
			t.Fatal(err)
		}

		return path
	}
}

func absent(_ *testing.T, dir string) string { return filepath.Join(dir, "no-such-proxy") }

// holder keeps the connection that the supervisor accepted, so that no
// finalizer closes it in the supervisor's place.
type holder struct {
	net.Listener

	accepted net.Conn
}

func (l *holder) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	l.accepted = conn

	return conn, err
}

// opaque is a listener whose connections don't give out their sockets.
type opaque struct{ net.Listener }

func (l opaque) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()

	return struct{ net.Conn }{conn}, err
}

// dialBoot listens for the boot's guest, and returns the guest's end.
func dialBoot(ctx context.Context, t *testing.T) (net.Listener, net.Conn) {
	t.Helper()

	listener := localSocket(ctx, t, "own")
	if listener == nil {
		// A panic, because nilaway doesn't know that t.Fatal ends the test.
		panic("no socket for the boot's guest")
	}

	guest, err := new(net.Dialer).DialContext(ctx, "unix", listener.Addr().String())
	if err != nil || guest == nil {
		panic(err)
	}

	t.Cleanup(func() { _ = guest.Close() })

	err = guest.SetReadDeadline(time.Now().Add(testLimit))
	if err != nil {
		t.Fatal(err)
	}

	return listener, guest
}

// refusedWith boots instance, and checks that the start fails with want and without the token.
func refusedWith(
	ctx context.Context, t *testing.T, fixture *world, instance vmprovider.Boot, want string,
) {
	t.Helper()

	got, err := fixture.supervisor.Supervise(ctx, instance)
	if got != nil {
		t.Cleanup(got.Close)
	}

	if got != nil || err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("Supervise() = %v, %v; want %q", got, err, want)
	}

	if leaks([]byte(err.Error())) {
		t.Error("the error exposed the token")
	}
}

// guestGone checks that nobody holds the other end of the guest's connection anymore.
func guestGone(t *testing.T, guest net.Conn) {
	t.Helper()

	_, err := io.Copy(io.Discard, guest)
	if errors.Is(err, os.ErrDeadlineExceeded) {
		t.Error("the guest's connection stayed open")
	}
}

// A boot whose proxy can't take the guest fails with the reason, and leaves
// nobody holding the guest's connection. Without a proxy, no machine boots.
func TestSuperviseWithoutAWorkingProxy(t *testing.T) {
	t.Parallel()

	whole := func(l net.Listener) net.Listener { return l }

	for _, variant := range []struct {
		name   string
		proxy  func(*testing.T, string) string
		listen func(net.Listener) net.Listener
		want   string
		boots  bool
	}{
		{"no proxy program", absent, whole, "start the workload proxy", false},
		{
			"a proxy that says nothing", standIn(silentFixture), whole,
			"did not report the guest's sign-in", true,
		},
		{
			"a guest's connection without a socket", realProxy,
			func(l net.Listener) net.Listener { return opaque{l} },
			"pass the guest's socket to the workload proxy", true,
		},
	} {
		t.Run(variant.name, func(t *testing.T) {
			t.Parallel()

			ctx, fixture := newWorld(t, variant.proxy)
			instance := fixture.instance(ctx, http.StatusOK)
			listener, guest := dialBoot(ctx, t)
			held := &holder{Listener: listener, accepted: nil}
			booted, listening := false, variant.listen(held)
			instance.PowerOn = func() (net.Listener, error) {
				booted = true

				return listening, nil
			}

			refusedWith(ctx, t, fixture, instance, variant.want)

			if booted != variant.boots {
				t.Fatalf("the machine booted: %v", booted)
			}

			// A machine that never booted has no guest's connection.
			if variant.boots {
				guestGone(t, guest)
			}

			runtime.KeepAlive(held)
		})
	}
}

// A boot whose container can't be recorded as created fails, and its main
// process never starts.
func TestSuperviseWithoutARecord(t *testing.T) {
	t.Parallel()

	ctx, fixture := newWorld(t, realProxy)
	instance := fixture.instance(ctx, http.StatusOK)
	ran := false
	instance.Created = func() error { return errRecord }
	instance.Ran = func() { ran = true }

	got, err := fixture.supervisor.Supervise(ctx, instance)
	if got != nil {
		t.Cleanup(got.Close)
	}

	if got != nil || !errors.Is(err, errRecord) || ran {
		t.Fatalf("Supervise() = %v, %v, and the process ran: %v", got, err, ran)
	}
}

// A proxy that has already exited before the supervisor opens its HTTP/2 control connection still fails with the
// sign-in error, and leaves nobody holding the guest's connection.
func TestSuperviseWhenProxyExitsBeforeOrders(t *testing.T) {
	t.Parallel()

	ctx, fixture := newWorld(t, standIn(silentFixture))
	fixture.supervisor.startWith = func(
		ctx context.Context, path string, log io.Writer, instance string, document handover.Document,
	) (*proxyProcess, *proxyproc.Guests, net.Conn, error) {
		proxy, guests, servers, err := startProxy(ctx, path, log, instance, document)
		if err == nil {
			<-proxy.done
		}

		return proxy, guests, servers, err
	}

	instance := fixture.instance(ctx, http.StatusOK)
	listener, guest := dialBoot(ctx, t)
	held := &holder{Listener: listener, accepted: nil}
	instance.PowerOn = func() (net.Listener, error) { return held, nil }

	refusedWith(ctx, t, fixture, instance, "did not report the guest's sign-in")
	guestGone(t, guest)
	runtime.KeepAlive(held)
}
