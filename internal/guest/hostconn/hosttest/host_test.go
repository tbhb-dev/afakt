// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hosttest_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
	"go.tbhb.dev/afakt/internal/guest/tasklog"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

// errortype has to know how the type is used.
var _ error = (*tls.CertificateVerificationError)(nil)

// memory is a listener for connections in memory.
type memory struct {
	conns  chan net.Conn
	closed chan struct{}
	close  func()
}

func (m *memory) Accept() (net.Conn, error) {
	select {
	case conn := <-m.conns:
		return conn, nil
	case <-m.closed:
		return nil, net.ErrClosed
	}
}

func (m *memory) Close() error {
	m.close()

	return nil
}

func (*memory) Addr() net.Addr { return &net.UnixAddr{Name: "memory", Net: "unix"} }

// The guest dials until the host takes it, and then answers each of the host's
// methods. The exec works although it was canceled, and the session goes on.
//
//nolint:funlen // one conversation, from the first dial to the shutdown
func TestFirstDial(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		host, guest, err := shared.New()
		if err != nil {
			t.Fatal(err)
		}

		closed := make(chan struct{})
		listener := &memory{make(chan net.Conn), closed, sync.OnceFunc(func() { close(closed) })}
		ctx, cancel := context.WithCancel(t.Context())
		served := make(chan error)

		ready := make(chan *guestconn.Control, 1)
		// No tunnel is opened here, so there's no Dial, and no container exits.
		hostConfig := guestconn.Config{ //nolint:exhaustruct_v5 // neither is used
			Ended: func(error) {},
			Ready: func(control *guestconn.Control) { ready <- control },
		}

		go func() { served <- guestconn.Serve(ctx, listener, host, hostConfig) }()

		var dials int

		config := hostconn.Config{
			Guest:        guest,
			SequenceFile: filepath.Join(t.TempDir(), "sequence"),
			Dial: func(context.Context) (net.Conn, error) {
				dials++
				if dials == 1 {
					return nil, net.ErrClosed
				}

				near, far := net.Pipe()
				listener.conns <- far

				return near, nil
			},
		}

		session, err := hostconn.Connect(ctx, config)
		if err != nil {
			t.Fatal(err)
		}

		answering := make(chan error)

		go func() { answering <- session.Serve(ctx, calls()) }()

		callEach(t, <-ready)

		err = <-answering // nil once the shutdown was answered
		if err != nil {
			t.Error(err)
		}

		data, err := os.ReadFile(config.SequenceFile)
		if err != nil || string(data) != strconv.Itoa(dials) || dials != 2 {
			t.Errorf("session number %q after %d dials: %v", data, dials, err)
		}

		cancel()

		err = <-served
		if err != nil {
			t.Error(err)
		}
	})
}

// overTCP dials a guest over TCP, and gives the host's end to listener once
// that accepts.
func overTCP(ctx context.Context, tcp net.Listener, listener *memory) (net.Conn, error) {
	guest, dialErr := new(net.Dialer).DialContext(ctx, "tcp", tcp.Addr().String())
	if dialErr != nil {
		return nil, fmt.Errorf("dial: %w", dialErr)
	}

	host, err := tcp.Accept()
	if err != nil {
		return nil, fmt.Errorf("accept: %w", err)
	}

	listener.conns <- host

	return guest, nil
}

// A guest with another workload's certificate gets no session, and keeps
// trying. On a pipe, the host's alert and the guest's first write would block
// each other until the handshake's time limit.
func TestRefusedGuestDialsAgain(t *testing.T) {
	t.Parallel()

	host, guest, hostErr := shared.New()
	_, other, otherErr := shared.New()
	tcp, listenErr := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")

	err := errors.Join(hostErr, otherErr, listenErr)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	defer func() { _ = tcp.Close() }()

	// The right host, and another workload's certificate.
	guest.ClientCertificate, guest.ClientKey = other.ClientCertificate, other.ClientKey
	closed := make(chan struct{})
	listener := &memory{make(chan net.Conn), closed, sync.OnceFunc(func() { close(closed) })}
	ended, ready := make(chan error, 8), make(chan *guestconn.Control, 1)
	served := make(chan error)
	hostConfig := guestconn.Config{ //nolint:exhaustruct_v5 // no tunnel and no container
		Ended: func(reason error) { ended <- reason },
		Ready: func(control *guestconn.Control) { ready <- control },
	}

	go func() { served <- guestconn.Serve(t.Context(), listener, host, hostConfig) }()

	var dials int

	ctx, cancel := context.WithCancel(t.Context())
	_, err = hostconn.Connect(ctx, hostconn.Config{
		Guest: guest, SequenceFile: filepath.Join(t.TempDir(), "sequence"),
		Dial: func(ctx context.Context) (net.Conn, error) {
			dials++
			if dials > 2 {
				cancel() // after the second dial

				return nil, net.ErrClosed
			}

			return overTCP(ctx, tcp, listener)
		},
	})

	_ = listener.Close()

	if !errors.Is(err, context.Canceled) || <-served != nil || len(ready) != 0 {
		t.Fatalf("connect: %v, ready %d times", err, len(ready))
	}

	reason := <-ended
	if _, ok := errors.AsType[*tls.CertificateVerificationError](reason); !ok {
		t.Errorf("ended: %v", reason)
	}
}

func answer[P, R any](result R) func(context.Context, P) (R, error) {
	return func(context.Context, P) (R, error) { return result, nil }
}

// calls answers each method, and exec only after 3 seconds.
func calls() hostconn.Calls {
	applied := guestv1.Security{Exec: guestv1.TaskSecurity{Landlock: "none"}, Main: nil}

	return hostconn.Calls{
		Health: answer[guestv1.HealthParams](
			guestv1.HealthResult{UptimeMs: 1, ContainerdReady: nil},
		),
		SyncClock: answer[guestv1.SyncClockParams](guestv1.SyncClockResult{}),
		ContainerCreate: answer[guestv1.ContainerCreateParams](
			guestv1.ContainerCreateResult{Applied: applied},
		),
		ContainerStart: answer[guestv1.ContainerStartParams](
			guestv1.ContainerStartResult{Started: true},
		),
		WorkspaceCheckout: answer[guestv1.WorkspaceCheckoutParams](
			guestv1.WorkspaceCheckoutResult{Commit: ""},
		),
		Exec: func(context.Context, guestv1.ExecParams) (guestv1.ExecResult, error) {
			time.Sleep(3 * time.Second)

			return guestv1.ExecResult{ExecId: "a", Started: true}, nil
		},
		Attach: answer[guestv1.AttachParams](guestv1.AttachResult{NextOffset: 0, Exited: false}),
		Signal: answer[guestv1.SignalParams](guestv1.SignalResult{}),
		Shutdown: answer[guestv1.ShutdownParams](
			guestv1.ShutdownResult{Saved: []guestv1.SavedDisk{"workspace"}},
		),
		Canceled: nil, WorkspaceDiff: nil,
	}
}

func callEach(t *testing.T, control *guestconn.Control) {
	t.Helper()

	tunnel := guestv1.ExecTunnel{
		Id: "t_00000000000000000000000000", InputId: "t_00000000000000000000000001", Offset: nil,
	}
	call := func(method string, params any) {
		err := control.Call(t.Context(), method, params, nil)
		if err != nil {
			t.Errorf("%s: %v", method, err)
		}
	}

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	command := guestv1.Command{Args: []string{"true"}, Dir: nil, Env: nil}
	exec := guestv1.ExecParams{Id: "a", Command: command} //nolint:exhaustruct_v5 // required

	err := control.Call(ctx, "exec", exec, nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("canceled exec: %v", err)
	}

	time.Sleep(3 * time.Second) // the late answer arrives

	call("health", guestv1.HealthParams{UnderscoreMeta: nil})
	call("syncClock", guestv1.SyncClockParams{ //nolint:exhaustruct_v5 // no _meta
		Now: "2026-01-01T00:00:00Z",
	})
	//nolint:exhaustruct_v5 // the required ones
	create := guestv1.ContainerCreateParams{
		Name: "a", Disk: "a", Digest: "sha256:" + strings.Repeat("0", 64), User: "1000", Hold: true,
		Security: guestv1.Security{Exec: guestv1.TaskSecurity{Landlock: "none"}, Main: nil},
	}
	call("container.create", create)

	held := guestv1.ContainerStartParams{Name: "a"} //nolint:exhaustruct_v5 // a held container
	call("container.start", held)
	call("attach", guestv1.AttachParams{
		UnderscoreMeta: nil, TaskId: "a", Tunnel: tunnel, TtySize: nil,
	})

	id := "a"
	term := guestv1.SignalParams{TaskId: &id, Signal: "TERM"} //nolint:exhaustruct_v5 // a task
	call("signal", term)
	call("shutdown", guestv1.ShutdownParams{UnderscoreMeta: nil, GraceMs: nil})
}

// pausing holds up what the guest sends and reads until a time, so that neither
// end gets an answer, and the host's writes block. Its queue is deeper than any
// test fills: HTTP/2 writes with a mutex held, and virtual time stands still while
// something waits for one.
type pausing struct {
	net.Conn

	until  *atomic.Pointer[time.Time]
	queue  chan []byte
	closed chan struct{}
	stop   func()
}

func newPausing(conn net.Conn, until *atomic.Pointer[time.Time]) *pausing {
	gone := make(chan struct{})
	made := &pausing{
		conn, until, make(chan []byte, 1<<10), gone, sync.OnceFunc(func() { close(gone) }),
	}

	go made.send()

	return made
}

func (p *pausing) Read(data []byte) (int, error) {
	count, err := p.Conn.Read(data)
	p.wait()

	return count, err
}

func (p *pausing) Write(data []byte) (int, error) {
	select {
	case p.queue <- bytes.Clone(data):
		return len(data), nil
	case <-p.closed:
		return 0, net.ErrClosed
	}
}

func (p *pausing) Close() error {
	p.stop()

	return p.Conn.Close()
}

func (p *pausing) wait() {
	if until := p.until.Load(); until != nil {
		time.Sleep(time.Until(*until))
	}
}

func (p *pausing) send() {
	for {
		select {
		case data := <-p.queue:
			p.wait()

			_, _ = p.Conn.Write(data)
		case <-p.closed:
			return
		}
	}
}

// pipeSession opens a session in memory, for virtual time, and returns what
// pauses its guest.
func pipeSession(t *testing.T) (*hostconn.Session, *guestconn.Control, func(time.Duration)) {
	t.Helper()

	closed, until := make(chan struct{}), new(atomic.Pointer[time.Time])
	listener := &memory{make(chan net.Conn), closed, sync.OnceFunc(func() { close(closed) })}
	session, control := openSession(t, listener, func(context.Context) (net.Conn, error) {
		near, far := net.Pipe()
		listener.conns <- far

		return newPausing(near, until), nil
	})

	return session, control, func(pause time.Duration) {
		until.Store(new(time.Now().Add(pause)))
	}
}

// Neither end loses the session when the other one pauses while output flows. A
// call fails at its own time limit meanwhile, and its late answer hurts no other.
func TestPause(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		session, control, pause := pipeSession(t)
		log, code := createLog(t, "flow"), 0
		bulk := bytes.Repeat([]byte("abcdefgh"), 1<<14)
		exec, done := openExec(t, session, control, "flow", log, &code)

		go func() { _ = session.Serve(t.Context(), calls()) }()

		go func() {
			defer log.Close()

			for _, length := range []time.Duration{30 * time.Second, time.Hour} {
				pause(length)
				writeLog(t, log, tasklog.Stdout, bulk)

				during := control.Call(t.Context(), "health", struct{}{}, nil)

				time.Sleep(length)

				after := control.Call(t.Context(), "health", struct{}{}, nil)
				if during == nil || after != nil {
					t.Errorf("pause of %v: %v, and then %v", length, during, after)
				}
			}
		}()

		checkExec(t, exec, done, slices.Repeat(bulk, 2), nil, 0, &code)
	})
}

// paused is function in a guest that pauses for an hour once it has the call,
// and takes two.
func paused[P, R any](
	pause func(time.Duration), function func(context.Context, P) (R, error),
) func(context.Context, P) (R, error) {
	return func(ctx context.Context, params P) (R, error) {
		pause(time.Hour)
		time.Sleep(2 * time.Hour)

		return function(ctx, params)
	}
}

// Neither end has a default time limit for a call that the guest has admitted.
func TestPausedCalls(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		session, control, pause := pipeSession(t)
		slow := calls()
		slow.ContainerCreate = paused(pause, slow.ContainerCreate)
		slow.ContainerStart = paused(pause, slow.ContainerStart)
		slow.Attach = paused(pause, slow.Attach)
		slow.Signal = paused(pause, slow.Signal)

		go func() { _ = session.Serve(t.Context(), slow) }()

		callEach(t, control)
	})
}
