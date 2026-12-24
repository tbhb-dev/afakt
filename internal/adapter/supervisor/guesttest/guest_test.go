// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guesttest_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

// testVM is a VM whose port is in memory. Its guest uses the real end of the
// connection.
type testVM struct {
	net.Listener // none: nobody asks for the address

	conns       chan net.Conn
	gone        chan struct{} // closes with the port
	once        sync.Once
	credentials shared.Guest
	config      supervisor.Config
	signed      int
	cancel      context.CancelFunc // ends the wait for the sign-in
}

func newMachine() *testVM {
	host, credentials, err := shared.New()
	if err != nil {
		panic(err)
	}

	machine := &testVM{ //nolint:exhaustruct_v5 // the rest starts at zero
		conns: make(chan net.Conn), gone: make(chan struct{}), credentials: credentials,
	}
	machine.config = supervisor.Config{Host: host, SignedIn: func() { machine.signed++ }}

	return machine
}

func (m *testVM) Accept() (net.Conn, error) {
	select {
	case conn := <-m.conns:
		return conn, nil
	case <-m.gone:
		return nil, net.ErrClosed
	}
}

// Close ends a blocked Accept at once, and gives its caller time to act before
// Close returns.
func (m *testVM) Close() error {
	m.once.Do(func() { close(m.gone) })
	time.Sleep(time.Millisecond)

	return nil
}

func (m *testVM) dial(context.Context) (net.Conn, error) {
	near, far := net.Pipe()

	select {
	case m.conns <- far:
		return near, nil
	case <-m.gone:
		return nil, net.ErrClosed
	}
}

// raw connects as the guest does, and then sends data and nothing else.
func (m *testVM) raw(ctx context.Context, data string) {
	near, far := net.Pipe()
	m.conns <- far

	conn, err := m.credentials.Connect(ctx, near)
	if err != nil {
		panic(err)
	}

	go func() { _, _ = io.Copy(io.Discard, conn) }()

	_, _ = io.WriteString(conn, data)
	_ = conn.Close()
}

func (m *testVM) client(
	t *testing.T,
	dial func(context.Context) (net.Conn, error),
) hostconn.Config {
	t.Helper()

	return hostconn.Config{
		Guest: m.credentials, Dial: dial, SequenceFile: filepath.Join(t.TempDir(), "sequence"),
	}
}

// connect signs the guest in.
func (m *testVM) connect(t *testing.T) (*supervisor.Guest, *hostconn.Session) {
	t.Helper()

	sessions, config := make(chan *hostconn.Session, 1), m.client(t, m.dial)

	go func() {
		session, _ := hostconn.Connect(t.Context(), config)
		sessions <- session
	}()

	guest, err := supervisor.Start(t.Context(), m, m.config)
	if err != nil || guest == nil || m.signed != 1 {
		panic(fmt.Sprintf("signed in %d times: %v", m.signed, err))
	}

	t.Cleanup(guest.Close) // it also works after the end

	return guest, <-sessions
}

func TestOneSession(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := newMachine()
		spare, accepted := net.Pipe()

		go func() { machine.conns <- accepted }()

		synctest.Wait() // so that Start accepts it before the guest's own connection

		guest, session := machine.connect(t)
		_, late := machine.dial(t.Context())

		time.Sleep(time.Hour)

		_, unused := spare.Read(make([]byte, 1))
		if !errors.Is(late, net.ErrClosed) || !errors.Is(unused, io.EOF) || guest.Err() != nil {
			t.Fatalf("new connection: %v, spare one: %v, guest: %v", late, unused, guest.Err())
		}

		// The host still answers, and it opens no tunnel.
		_, err := session.Dial(t.Context(), "model.test", 443)
		if err == nil || err.Error() != "CONNECT refused: 502" {
			t.Errorf("tunnel: %v", err)
		}
	})
}

func TestEndedSession(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		end  func(*supervisor.Guest, *hostconn.Session)
		want error
	}{
		"lost": {func(_ *supervisor.Guest, session *hostconn.Session) {
			_ = session.Close()
		}, guestconn.ErrLost},
		"violation": {func(_ *supervisor.Guest, session *hostconn.Session) {
			_ = session.Send([]byte("[]"))
		}, guestconn.ErrViolation},
		"Close": {func(guest *supervisor.Guest, _ *hostconn.Session) { guest.Close() }, guestconn.ErrStopped},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				guest, session := newMachine().connect(t)
				test.end(guest, session)
				<-guest.Ended()
				synctest.Wait()

				if !errors.Is(guest.Err(), test.want) ||
					session.Send([]byte("{}")) == nil {
					t.Errorf("ended: %v", guest.Err())
				}
			})
		})
	}
}

func TestFailedSignIn(t *testing.T) {
	t.Parallel()

	const late = "no sign-in from the guest within a minute: the VM image may not belong to this afakt, " +
		"or the computer is busy (last attempt: "

	for name, test := range map[string]struct {
		act   func(context.Context, *testVM)
		after time.Duration
		want  string
	}{
		"no guest": {func(context.Context, *testVM) {}, time.Minute, late + "none)"},
		"guest that gives up": {
			func(ctx context.Context, machine *testVM) { machine.raw(ctx, "") },
			time.Minute, late + "guest connection lost)",
		},
		"broken protocol": {
			func(ctx context.Context, machine *testVM) {
				machine.raw(ctx, "PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n\xff\xff\xff\x00\x00\x00\x00\x00\x00")
			}, 0,
			"the guest's sign-in failed: guest exceeded a connection limit: frame of 16777215 bytes",
		},
		"ended VM": {
			func(_ context.Context, machine *testVM) { _ = machine.Close() },
			0, "the VM ended before its guest signed in",
		},
		"canceled": {
			func(_ context.Context, machine *testVM) { machine.cancel() },
			0, "stopped waiting for the guest's sign-in: context canceled",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				machine, began := newMachine(), time.Now()

				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()

				machine.cancel = cancel

				go test.act(ctx, machine)

				_, err := supervisor.Start(ctx, machine, machine.config)

				// Closing the port takes a millisecond.
				took := time.Since(began).Truncate(time.Second)
				if err == nil || err.Error() != test.want || took != test.after ||
					machine.signed != 0 {
					t.Errorf("after %v: %v", took, err)
				}

				<-machine.gone
			})
		})
	}
}

// Each end refuses the other's certificate at once. On a pipe, the alert and the
// guest's first write would block each other.
func TestRefusedCertificates(t *testing.T) {
	t.Parallel()

	other := newMachine().credentials

	for name, change := range map[string]func(*shared.Guest){
		"guest's": func(g *shared.Guest) {
			g.ClientCertificate, g.ClientKey = other.ClientCertificate, other.ClientKey
		},
		"host's": func(g *shared.Guest) { g.HostCertificate = other.HostCertificate },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			listener, listenErr := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
			if listenErr != nil {
				panic(listenErr)
			}

			machine, failed := newMachine(), make(chan error, 1)
			change(&machine.credentials)

			ctx, cancel := context.WithCancel(t.Context())

			go func() {
				defer cancel()

				_, err := supervisor.Start(ctx, listener, machine.config)
				failed <- err
			}()

			guest := machine.client(t, func(ctx context.Context) (net.Conn, error) {
				return new(net.Dialer).DialContext(ctx, "tcp", listener.Addr().String())
			})
			_, _ = hostconn.Connect(ctx, guest) // until Start returns

			err := <-failed
			if err == nil || machine.signed != 0 ||
				err.Error() != "the guest and its supervisor refused each other's certificates" {
				t.Error(err)
			}
		})
	}
}
