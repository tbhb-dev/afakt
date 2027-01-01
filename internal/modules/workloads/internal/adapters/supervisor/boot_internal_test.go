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
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyinherit"
)

// Names under which the test binary stands in for a proxy that fails during boot.
const (
	// silentFixture accepts the supervisor's connection, sends no messages, and stays until the supervisor ends it.
	silentFixture = "proxy-without-a-message"
	// exitingFixture reads its handover and exits before it answers.
	exitingFixture = "proxy-that-exits"
)

var errRecord = errors.New("the server's record can't be written")

// bootStandIn returns what the test binary does under the name that it has, or nil.
func bootStandIn() func() error {
	switch filepath.Base(os.Args[0]) {
	case silentFixture:
		return silentStandIn
	case exitingFixture:
		return exitingStandIn
	default:
		return nil
	}
}

func silentStandIn() error {
	control, err := standInControl()
	if err != nil {
		return err
	}

	serveOneUntilGone(control, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))

	return nil
}

func exitingStandIn() error {
	control, err := standInControl()
	if err != nil {
		return err
	}

	// It ends only once the supervisor speaks to it, so that the supervisor's first write still finds it.
	_, err = control.Read(make([]byte, 1))
	if err != nil {
		return fmt.Errorf("hear the supervisor: %w", err)
	}

	return nil
}

// standInControl reads what the supervisor hands its proxy, says that it's shut in, and returns the supervisor's
// connection. The guest's connections stay unread, so no guest signs in.
func standInControl() (net.Conn, error) {
	handed := handover.NewReader(os.Stdin)

	document, err := handed.Document()
	if err != nil {
		return nil, fmt.Errorf("read the handover: %w", err)
	}

	_, err = os.Stdout.WriteString(handover.Ready)
	if err != nil {
		return nil, fmt.Errorf("say that it's shut in: %w", err)
	}

	_, err = handed.Values()
	if err != nil {
		return nil, fmt.Errorf("read the values: %w", err)
	}

	_, control, _, err := proxyinherit.Inherit(document.Inherited)
	if err != nil {
		return nil, fmt.Errorf("inherit the supervisor's connection: %w", err)
	}

	return control, nil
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

// A boot whose proxy can't take the guest fails with the reason, and leaves
// nobody holding the guest's connection.
func TestSuperviseWithoutAWorkingProxy(t *testing.T) {
	t.Parallel()

	whole := func(l net.Listener) net.Listener { return l }

	for _, variant := range []struct {
		name   string
		proxy  func(*testing.T, string) string
		listen func(net.Listener) net.Listener
		want   []string
	}{
		{"no proxy program", absent, whole, []string{"start the workload proxy"}},
		{
			"a proxy that says nothing", standIn(silentFixture), whole,
			[]string{"did not report the guest's sign-in"},
		},
		{
			"a proxy that exits before it answers", standIn(exitingFixture), whole,
			[]string{"did not report the guest's sign-in", "start the workload proxy's connection"},
		},
		{
			"a guest's connection without a socket", realProxy,
			func(l net.Listener) net.Listener { return opaque{l} },
			[]string{"pass the guest's socket to the workload proxy"},
		},
	} {
		t.Run(variant.name, func(t *testing.T) {
			t.Parallel()

			ctx, fixture := newWorld(t, variant.proxy)
			instance := fixture.instance(ctx, http.StatusOK)
			listener, guest := dialBoot(ctx, t)
			held := &holder{Listener: listener, accepted: nil}
			port, booted := variant.listen(held), false
			instance.Machine = func(context.Context) (net.Listener, error) {
				booted = true

				return port, nil
			}

			failsToBoot(ctx, t, fixture, instance, variant.want)

			// Without a proxy, no machine boots, so nobody takes the guest's connection.
			if booted == (variant.name == "no proxy program") {
				t.Errorf("booted: %t", booted)
			}

			if booted {
				isClosed(t, guest)
			}

			runtime.KeepAlive(held)
		})
	}
}

// failsToBoot fails the test unless the boot of instance fails with an error that has one of want, and no token.
func failsToBoot(
	ctx context.Context,
	t *testing.T,
	fixture *world,
	instance vmprovider.Boot,
	want []string,
) {
	t.Helper()

	got, err := fixture.supervisor.Supervise(ctx, instance)
	if got != nil {
		t.Cleanup(got.Close)
	}

	if got != nil || err == nil || !hasReason(err, want) {
		t.Fatalf("Supervise() = %v, %v; want one of %q", got, err, want)
	}

	if leaks([]byte(err.Error())) {
		t.Error("the error exposed the token")
	}
}

// isClosed fails the test unless the supervisor's side of the guest's connection is closed.
func isClosed(t *testing.T, guest net.Conn) {
	t.Helper()

	_, err := io.Copy(io.Discard, guest)
	if errors.Is(err, os.ErrDeadlineExceeded) {
		t.Error("the guest's connection stayed open")
	}
}

func hasReason(err error, want []string) bool {
	if err == nil {
		return false
	}

	return slices.ContainsFunc(want, func(reason string) bool {
		return strings.Contains(err.Error(), reason)
	})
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
