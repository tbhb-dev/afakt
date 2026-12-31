// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"context"
	"crypto/x509"
	"encoding/pem"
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

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
)

// The names under which the test binary stands in for a proxy that reads its
// handover and ends: without a ready line, or right after one.
const (
	silentFixture = "proxy-without-ready-line"
	dyingFixture  = "proxy-ending-after-ready-line"
)

var errRecord = errors.New("the server's record can't be written")

// bootStandIn returns what the test binary does under the name that it has, or nil.
func bootStandIn() func() error {
	switch filepath.Base(os.Args[0]) {
	case silentFixture:
		return silentProxy
	case dyingFixture:
		return dyingProxy
	default:
		return nil
	}
}

func silentProxy() error {
	_, err := io.Copy(io.Discard, os.Stdin)
	if err != nil {
		return fmt.Errorf("read the handover: %w", err)
	}

	return nil
}

func dyingProxy() error {
	cert, err := newCertificate("proxy.test", x509.ExtKeyUsageServerAuth)
	if err != nil {
		return err
	}

	err = silentProxy()
	if err != nil {
		return err
	}

	block := &pem.Block{Type: "CERTIFICATE", Headers: nil, Bytes: cert.Certificate[0]}

	return handover.Ready{Certificate: string(pem.EncodeToMemory(block))}.Encode(os.Stdout)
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
		want   string
	}{
		{"no proxy program", absent, whole, "start the workload proxy"},
		{"a proxy that says nothing", standIn(silentFixture), whole, "did not send its ready line"},
		{"a proxy that ends once ready", standIn(dyingFixture), whole, "open the guest control session"},
		{
			"a guest's connection without a socket", realProxy,
			func(l net.Listener) net.Listener { return opaque{l} },
			"pass the guest's socket to the workload proxy",
		},
	} {
		t.Run(variant.name, func(t *testing.T) {
			t.Parallel()

			ctx, fixture := newWorld(t, variant.proxy)
			instance := fixture.instance(ctx, http.StatusOK)
			listener, guest := dialBoot(ctx, t)
			held := &holder{Listener: listener, accepted: nil}
			instance.Guest = variant.listen(held)

			got, err := fixture.supervisor.Supervise(ctx, instance)
			if got != nil {
				t.Cleanup(got.Close)
			}

			if got != nil || err == nil || !strings.Contains(err.Error(), variant.want) {
				t.Fatalf("Supervise() = %v, %v; want %q", got, err, variant.want)
			}

			if leaks([]byte(err.Error())) {
				t.Error("the error exposed the token")
			}

			_, err = io.Copy(io.Discard, guest)
			if errors.Is(err, os.ErrDeadlineExceeded) {
				t.Error("the guest's connection stayed open")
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
