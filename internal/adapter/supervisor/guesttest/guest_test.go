// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guesttest_test

import (
	"cmp"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

// vm is a VM's port, in memory, and the certificates of its guest.
type vm struct {
	conns  chan net.Conn
	closed chan struct{}
	shut   atomic.Bool
	host   *shared.Host
	guest  hostconn.Config
}

func boot(t *testing.T) *vm {
	t.Helper()

	host, guest, err := shared.New()
	if err != nil {
		t.Fatal(err)
	}

	machine := &vm{ //nolint:exhaustruct_v5 // the port is open
		conns: make(chan net.Conn), closed: make(chan struct{}), host: host,
	}
	machine.guest = hostconn.Config{
		Guest: guest, Dial: machine.dial, SequenceFile: filepath.Join(t.TempDir(), "sequence"),
	}

	return machine
}

func (v *vm) Accept() (net.Conn, error) {
	select {
	case conn := <-v.conns:
		return conn, nil
	case <-v.closed:
		return nil, net.ErrClosed
	}
}

// Close returns only once whoever was in Accept has acted on the end.
func (v *vm) Close() error {
	if v.shut.CompareAndSwap(false, true) {
		close(v.closed)
		synctest.Wait()
	}

	return nil
}

func (*vm) Addr() net.Addr { return &net.UnixAddr{Name: "memory", Net: "unix"} }

func (v *vm) dial(context.Context) (net.Conn, error) {
	near, far := net.Pipe()

	select {
	case v.conns <- far:
		return near, nil
	case <-v.closed:
		return nil, net.ErrClosed
	}
}

// up signs the guest in.
func (v *vm) up(t *testing.T, signedIn func()) (*supervisor.Guest, *hostconn.Session) {
	t.Helper()

	sessions := make(chan *hostconn.Session, 1)

	go func() {
		session, _ := hostconn.Connect(t.Context(), v.guest)
		sessions <- session
	}()

	config := supervisor.Config{Host: v.host, SignedIn: signedIn}

	guest, err := supervisor.Start(t.Context(), v, config)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	return guest, <-sessions
}

// The host has one session. Neither the end of the VM's port nor a connection
// that it accepted before that touches it.
func TestOneSession(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine, signedIn, early := boot(t), 0, make(chan net.Conn, 1)

		go func() {
			conn, _ := machine.dial(t.Context())
			early <- conn
		}()

		guest, session := machine.up(t, func() { signedIn++ })
		if !machine.shut.Load() || signedIn != 1 {
			t.Errorf("port closed: %v, signed in %d times", machine.shut.Load(), signedIn)
		}

		late := machine.guest
		late.Dial = func(context.Context) (net.Conn, error) { return <-early, nil }
		ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond)

		_, err := hostconn.Connect(ctx, late)
		if err == nil {
			t.Error("a second session")
		}

		cancel()
		time.Sleep(time.Hour)

		// The session still answers, and refuses the tunnel.
		_, err = session.Dial(t.Context(), "model.test", 443)

		refused, ok := errors.AsType[*hostconn.TunnelError](err)
		if !ok || refused.StatusCode != http.StatusBadGateway {
			t.Errorf("tunnel: %v", err)
		}

		_ = session.Close()

		<-guest.Ended()

		if !errors.Is(guest.Err(), guestconn.ErrLost) {
			t.Errorf("ended: %v", guest.Err())
		}

		guest.Close()
	})
}

func TestViolation(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		guest, session := boot(t).up(t, func() {})

		err := session.Send([]byte("{}"))

		<-guest.Ended()

		if err != nil || !errors.Is(guest.Err(), guestconn.ErrViolation) {
			t.Errorf("send: %v, ended: %v", err, guest.Err())
		}

		guest.Close()
	})
}

// Close ends a session, also from two places at once and again later.
func TestClose(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		guest, _ := boot(t).up(t, func() {})

		go guest.Close()

		guest.Close()

		select {
		case <-guest.Ended():
		default:
			t.Error("the session runs on after Close")
		}

		guest.Close()

		if !errors.Is(guest.Err(), guestconn.ErrStopped) {
			t.Errorf("ended: %v", guest.Err())
		}
	})
}

// silent opens a connection and never signs in on it.
func (v *vm) silent(ctx context.Context) { _, _ = v.dial(ctx) }

// flood has the right certificate, but its first HTTP/2 frame is too large.
func (v *vm) flood(ctx context.Context) {
	conn, err := v.dial(ctx)
	if err != nil {
		return
	}

	secured, err := v.guest.Guest.Connect(ctx, conn)
	if err == nil {
		_, _ = io.WriteString(secured,
			"PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n\xff\xff\xff\x00\x00\x00\x00\x00\x00")
	}
}

// Each failure ends Start at its time, with its text, and leaves no goroutine:
// synctest fails if one stays.
func TestStartFails(t *testing.T) {
	t.Parallel()

	const late = "no sign-in from the guest within a minute: the VM image may not belong to this " +
		"afakt, or the computer is busy (last attempt: "

	for name, test := range map[string]struct {
		guest         func(*vm, context.Context)
		cancel, after time.Duration // when ctx ends, if it does, and when Start returns
		want          string
	}{
		"no guest":       {func(*vm, context.Context) {}, 0, time.Minute, late + "none)"},
		"a silent guest": {(*vm).silent, 0, time.Minute, late + "guest connection handshake: "},
		"the VM ends": {func(machine *vm, ctx context.Context) {
			machine.silent(ctx)
			time.Sleep(time.Second)

			_ = machine.Close()
		}, 0, time.Second, "the VM ended before its guest signed in"},
		"a violation": {(*vm).flood, 0, 0, "the guest didn't sign in: guest exceeded a connection"},
		"ctx ends":    {(*vm).silent, time.Second, time.Second, "stopped waiting for the guest"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				machine, began := boot(t), time.Now()
				go test.guest(machine, t.Context())

				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()

				time.AfterFunc(cmp.Or(test.cancel, time.Hour), cancel)

				//nolint:exhaustruct_v5 // nobody signs in
				_, err := supervisor.Start(ctx, machine, supervisor.Config{Host: machine.host})
				if err == nil || !strings.HasPrefix(err.Error(), test.want) ||
					errors.Is(err, context.Canceled) != (test.cancel > 0) {
					t.Errorf("got %v, want %s", err, test.want)
				}

				if time.Since(began) != test.after || !machine.shut.Load() {
					t.Errorf("after %v, port closed: %v", time.Since(began), machine.shut.Load())
				}
			})
		})
	}
}

// Over TCP, because on a pipe the host's alert and the guest's first write would
// block each other. So this runs in real time, until Start returns.
func TestRefused(t *testing.T) {
	t.Parallel()

	machine, other := boot(t), boot(t).guest.Guest

	port, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	// The right host, and another boot's certificate.
	other.HostCertificate = machine.guest.Guest.HostCertificate
	machine.guest.Guest = other
	machine.guest.Dial = func(ctx context.Context) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", port.Addr().String())
	}
	ctx, cancel := context.WithCancel(t.Context())
	gone := make(chan struct{})

	go func() {
		defer close(gone)

		_, _ = hostconn.Connect(ctx, machine.guest)
	}()

	//nolint:exhaustruct_v5 // nobody signs in
	_, err = supervisor.Start(ctx, port, supervisor.Config{Host: machine.host})
	if err == nil ||
		err.Error() != "the guest and its supervisor refused each other's certificates" {
		t.Errorf("start: %v", err)
	}

	cancel()
	<-gone
}
