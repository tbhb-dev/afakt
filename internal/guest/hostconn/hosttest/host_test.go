// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hosttest_test

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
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
// methods. It does nothing with a cancel, and the session goes on.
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

// announced tells when Serve first asks for a connection. A TCP guest that
// dials before that spends its handshake's time limit while Serve still starts.
type announced struct {
	net.Listener

	accepting func()
}

func (a announced) Accept() (net.Conn, error) {
	a.accepting()

	return a.Listener.Accept() //nolint:wrapcheck // as the listener says it
}

// hostOnTCP is Serve on a loopback port.
type hostOnTCP struct {
	address string
	ended   chan error // the first reason why a connection ended
	ready   chan *guestconn.Control
	stop    func() // ends Serve, and waits for it
}

func serveTCP(t *testing.T, host *shared.Host) hostOnTCP {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends a test
	}

	ctx, cancel := context.WithCancel(t.Context())
	served := make(chan error)
	ended := make(chan error, 1)
	ready := make(chan *guestconn.Control, 1)
	config := guestconn.Config{ //nolint:exhaustruct_v5 // no tunnel and no container
		Ended: func(reason error) {
			select {
			case ended <- reason:
			default:
			}
		},
		Ready: func(control *guestconn.Control) { ready <- control },
	}

	accepting := make(chan struct{})
	waited := announced{listener, sync.OnceFunc(func() { close(accepting) })}

	go func() { served <- guestconn.Serve(ctx, waited, host, config) }()

	<-accepting

	return hostOnTCP{listener.Addr().String(), ended, ready, func() {
		cancel()
		check(t, <-served)
	}}
}

// A guest with another workload's credentials never gets a session, and keeps
// trying. This needs TCP: on a pipe, the host's alert and the guest's first
// write block each other until the handshake's time limit.
func TestRefusedGuestDialsAgain(t *testing.T) {
	t.Parallel()

	host, guest := workloadCredentials(t)
	_, other := workloadCredentials(t)
	// The right host, and another workload's certificate.
	guest.ClientCertificate, guest.ClientKey = other.ClientCertificate, other.ClientKey
	server := serveTCP(t, host)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	dialed := make(chan struct{}, 2)
	connected := make(chan error)
	config := hostconn.Config{
		Guest:        guest,
		SequenceFile: filepath.Join(t.TempDir(), "sequence"),
		Dial: func(ctx context.Context) (net.Conn, error) {
			select {
			case dialed <- struct{}{}:
			default:
			}

			return new(net.Dialer).DialContext(ctx, "tcp", server.address)
		},
	}

	go func() {
		_, err := hostconn.Connect(ctx, config)
		connected <- err
	}()

	select {
	case reason := <-server.ended:
		if _, ok := errors.AsType[*tls.CertificateVerificationError](reason); !ok {
			t.Errorf("ended: %v", reason)
		}
	case err := <-connected:
		t.Fatalf("connect returned before the host refused: %v", err)
	}

	<-dialed
	<-dialed
	cancel()

	err := <-connected
	if !errors.Is(err, context.Canceled) {
		t.Errorf("connect: %v", err)
	}

	server.stop()

	if len(server.ready) != 0 {
		t.Error("ready for a refused guest")
	}
}

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Error(err)
	}
}

func workloadCredentials(t *testing.T) (*shared.Host, shared.Guest) {
	t.Helper()

	host, guest, err := shared.New()
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends a test
	}

	return host, guest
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
		Exec: func(context.Context, guestv1.ExecParams) (guestv1.ExecResult, error) {
			time.Sleep(3 * time.Second)

			return guestv1.ExecResult{ExecId: "a", Started: true}, nil
		},
		Attach: answer[guestv1.AttachParams](guestv1.AttachResult{NextOffset: 0, Exited: false}),
		Signal: answer[guestv1.SignalParams](guestv1.SignalResult{}),
		Shutdown: answer[guestv1.ShutdownParams](
			guestv1.ShutdownResult{Saved: []guestv1.SavedDisk{"workspace"}},
		),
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
	call("attach", guestv1.AttachParams{UnderscoreMeta: nil, TaskId: "a", Tunnel: tunnel})

	id := "a"
	term := guestv1.SignalParams{TaskId: &id, Signal: "TERM"} //nolint:exhaustruct_v5 // a task
	call("signal", term)
	call("shutdown", guestv1.ShutdownParams{UnderscoreMeta: nil, GraceMs: nil})
}
