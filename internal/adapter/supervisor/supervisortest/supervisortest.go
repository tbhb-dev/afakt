// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package supervisortest has a VM in memory, whose guest signs in to a supervisor.
package supervisortest

import (
	"context"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

const (
	room         = 200_000 // bytes that arrive while the guest doesn't read
	digestLength = 64
)

// Machine is a VM whose port is in memory. Its guest uses the real end of the
// connection.
type Machine struct {
	Conns       chan net.Conn
	Gone        chan struct{} // closes with the port
	once        sync.Once
	Credentials shared.Guest
	Config      supervisor.Config
	Signed      int
	Cancel      context.CancelFunc // ends the wait of Start
	Codes       []int

	sequence string
	Calls    hostconn.Calls
	Flaky    bool                   // the guest loses its first connection
	Deaf     int                    // how many of the first requests it loses
	Session  chan *hostconn.Session // the guest's, once it has signed in
	Started  chan guestv1.RequestId // of each container.start

	Until atomic.Pointer[time.Time] // when the guest reads again
	Room  int                       // how much arrives until then
}

// Answer is a call of the guest that always has the same result.
func Answer[P, R any](result R) func(context.Context, P) (R, error) {
	return func(context.Context, P) (R, error) { return result, nil }
}

// New makes a machine whose guest can sign in.
func New(t *testing.T) *Machine {
	t.Helper()

	host, credentials, err := shared.New()
	if err != nil {
		panic(err)
	}

	machine := &Machine{ //nolint:exhaustruct_v5 // the rest starts at zero
		Room:  room,
		Conns: make(chan net.Conn), Gone: make(chan struct{}), Credentials: credentials,
		sequence: filepath.Join(t.TempDir(), "sequence"),
		Session:  make(chan *hostconn.Session, 1), Started: make(chan guestv1.RequestId, 1),
	}
	machine.Until.Store(new(time.Time))

	security := guestv1.Security{Exec: guestv1.TaskSecurity{Landlock: "none"}, Main: nil}
	machine.Calls = hostconn.Calls{ //nolint:exhaustruct_v5 // what Start calls
		SyncClock: Answer[guestv1.SyncClockParams](guestv1.SyncClockResult{}),
		ContainerCreate: Answer[guestv1.ContainerCreateParams](
			guestv1.ContainerCreateResult{Applied: security},
		),
		ContainerStart: func(
			ctx context.Context, _ guestv1.ContainerStartParams,
		) (guestv1.ContainerStartResult, error) {
			machine.Started <- hostconn.RequestID(ctx)

			return guestv1.ContainerStartResult{Started: true}, nil
		},
	}
	machine.Config = supervisor.Config{ //nolint:exhaustruct_v5 // no OnAttach
		Host: host, SignedIn: func() { machine.Signed++ },
		Exited: func(code int) { machine.Codes = append(machine.Codes, code) },
		Create: guestv1.ContainerCreateParams{ //nolint:exhaustruct_v5 // the required ones
			Name: "main", Disk: "image", Digest: "sha256:" + strings.Repeat("0", digestLength),
			User: "1000:1000", Hold: true, Security: security,
		},
	}

	return machine
}

// Addr makes Machine a [net.Listener]. Nobody asks for the address.
func (*Machine) Addr() net.Addr { return nil }

// Accept waits for the guest to connect, or for the port to close.
func (m *Machine) Accept() (net.Conn, error) {
	select {
	case conn := <-m.Conns:
		return conn, nil
	case <-m.Gone:
		return nil, net.ErrClosed
	}
}

// Close ends a blocked Accept at once, and gives its caller time to act before
// Close returns.
func (m *Machine) Close() error {
	m.once.Do(func() { close(m.Gone) })
	time.Sleep(time.Millisecond)

	return nil
}

// Dial connects the guest to its host.
func (m *Machine) Dial(context.Context) (net.Conn, error) {
	near, far := net.Pipe()

	select {
	case m.Conns <- far:
		if m.Flaky {
			m.Flaky = false
			_ = near.Close()
		}

		arrived := make(queue, m.Room)

		go func() { _, _ = io.Copy(arrived, near); close(arrived) }()

		return pausing{near, m, arrived}, nil
	case <-m.Gone:
		return nil, net.ErrClosed
	}
}

// queue is a VM's buffer for what the guest hasn't read.
type queue chan byte

func (q queue) Write(data []byte) (int, error) {
	for _, next := range data {
		q <- next
	}

	return len(data), nil
}

// pausing is the guest's end of a connection, which reads nothing while the guest
// is paused.
type pausing struct {
	net.Conn

	machine *Machine
	arrived queue
}

func (p pausing) Read(data []byte) (int, error) {
	next, ok := <-p.arrived
	time.Sleep(time.Until(*p.machine.Until.Load()))

	if !ok {
		return 0, io.EOF
	}

	return copy(data, []byte{next}), nil
}

// Raw connects as the guest does, and then sends data and nothing else.
func (m *Machine) Raw(ctx context.Context, data string) {
	near, far := net.Pipe()
	m.Conns <- far

	conn, err := m.Credentials.Connect(ctx, near)
	if err != nil {
		panic(err)
	}

	go func() { _, _ = io.Copy(io.Discard, conn) }()

	_, _ = io.WriteString(conn, data)
	_ = conn.Close()
}

// Client is the configuration of a guest that connects with dial.
func (m *Machine) Client(dial func(context.Context) (net.Conn, error)) hostconn.Config {
	return hostconn.Config{Guest: m.Credentials, Dial: dial, SequenceFile: m.sequence}
}

// Boot signs the guest in, and answers the host until the session is over.
func (m *Machine) Boot(ctx context.Context) {
	session, err := hostconn.Connect(ctx, m.Client(m.Dial))
	if err != nil {
		return // the test has ended
	}

	for range m.Deaf {
		_, _ = session.Receive()
	}

	m.Session <- session

	_ = session.Serve(ctx, m.Calls)
}

// Connect boots the guest, and ends the context of Start after that.
func (m *Machine) Connect(t *testing.T) (*supervisor.Guest, *hostconn.Session) {
	t.Helper()

	go m.Boot(t.Context())

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	guest, err := supervisor.Start(ctx, m, m.Config)
	if err != nil || guest == nil || m.Signed != 1 {
		panic(fmt.Sprintf("signed in %d times: %v", m.Signed, err))
	}

	t.Cleanup(guest.Close) // it also works after the end

	return guest, <-m.Session
}

// Create makes the guest do work when it creates the container.
func (m *Machine) Create(work func() error) {
	done := m.Calls.ContainerCreate
	m.Calls.ContainerCreate = func(
		ctx context.Context, params guestv1.ContainerCreateParams,
	) (guestv1.ContainerCreateResult, error) {
		result, _ := done(ctx, params)

		return result, work()
	}
}

// Pause keeps the guest from reading for so long.
func (m *Machine) Pause(length time.Duration) { m.Until.Store(new(time.Now().Add(length))) }

// Upstream is the other side of a tunnel.
type Upstream struct{ net.Conn }

// CloseWrite closes the whole connection, because a pipe has no half that closes.
func (u Upstream) CloseWrite() error { return u.Close() } //nolint:wrapcheck // as it is

// DialFunc is a function that connects a tunnel, as a [guestconn.Dialer].
type DialFunc func(ctx context.Context, name string, port uint16) (guestconn.Conn, error)

// Dial calls the function.
func (d DialFunc) Dial(ctx context.Context, name string, port uint16) (interface {
	net.Conn
	CloseWrite() error
}, error,
) {
	return d(ctx, name, port)
}
