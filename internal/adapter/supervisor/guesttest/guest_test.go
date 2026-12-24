// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guesttest_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

// vm is a VM: its port, in memory, and the guest in it.
type vm struct {
	conns  chan net.Conn
	closed chan struct{}
	shut   atomic.Bool

	config  supervisor.Config
	guest   hostconn.Config
	calls   hostconn.Calls
	paused  atomic.Pointer[time.Time] // until then, the guest reads nothing
	session chan *hostconn.Session
	started chan guestv1.RequestId
	exited  chan int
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
		return pausing{near, &v.paused}, nil
	case <-v.closed:
		return nil, net.ErrClosed
	}
}

type pausing struct {
	net.Conn

	until *atomic.Pointer[time.Time]
}

func (p pausing) Read(data []byte) (int, error) {
	count, err := p.Conn.Read(data)
	if until := p.until.Load(); until != nil {
		time.Sleep(time.Until(*until))
	}

	return count, err //nolint:wrapcheck // as it is
}

//nolint:ireturn // the method's own type
func answer[P, R any](context.Context, P) (R, error) {
	var result R

	return result, nil
}

// stuck answers only when its session is over.
//
//nolint:ireturn,unparam // the method's own type, which the signature needs
func stuck[P, R any](ctx context.Context, _ P) (R, error) {
	var result R

	<-ctx.Done()

	return result, ctx.Err() //nolint:wrapcheck // as it is
}

// boot makes a VM whose guest answers each call at once.
func boot(t *testing.T) *vm {
	t.Helper()

	host, guest, err := shared.New()
	if err != nil {
		t.Fatal(err)
	}

	machine := &vm{ //nolint:exhaustruct_v5 // the port is open, and nothing pauses
		conns: make(chan net.Conn), closed: make(chan struct{}),
		session: make(chan *hostconn.Session, 1), started: make(chan guestv1.RequestId, 1),
		exited: make(chan int, 2),
	}
	machine.guest = hostconn.Config{
		Guest: guest, Dial: machine.dial, SequenceFile: filepath.Join(t.TempDir(), "sequence"),
	}
	machine.config = supervisor.Config{
		Host: host, SignedIn: func() {}, OnAttach: nil,
		Exited: func(code int) { machine.exited <- code },
		Create: guestv1.ContainerCreateParams{ //nolint:exhaustruct_v5 // the required ones
			Name: "main", Disk: "image", Digest: "sha256:" + strings.Repeat("0", 64),
			User: "1000:1000", Hold: true,
			Security: guestv1.Security{Exec: guestv1.TaskSecurity{Landlock: "none"}, Main: nil},
		},
	}
	machine.calls = hostconn.Calls{ //nolint:exhaustruct_v5 // Start makes no other calls
		SyncClock: answer[guestv1.SyncClockParams, guestv1.SyncClockResult],
		ContainerCreate: func(
			_ context.Context, params guestv1.ContainerCreateParams,
		) (guestv1.ContainerCreateResult, error) {
			return guestv1.ContainerCreateResult{Applied: params.Security}, nil
		},
		ContainerStart: func(
			ctx context.Context, _ guestv1.ContainerStartParams,
		) (guestv1.ContainerStartResult, error) {
			machine.started <- hostconn.RequestID(ctx)

			return guestv1.ContainerStartResult{Started: true}, nil
		},
	}

	return machine
}

// run signs the guest in, and serves its only session.
func (v *vm) run(ctx context.Context) {
	session, err := hostconn.Connect(ctx, v.guest)
	if err == nil {
		v.session <- session

		_ = session.Serve(ctx, v.calls)
	}
}

// up starts the guest and its supervisor.
func (v *vm) up(t *testing.T) (*supervisor.Guest, *hostconn.Session) {
	t.Helper()

	go v.run(t.Context())

	guest, err := supervisor.Start(t.Context(), v, v.config)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	return guest, <-v.session
}

func report(t *testing.T, session *hostconn.Session, params guestv1.ContainerExitedParams) {
	t.Helper()

	params.Name = "main"

	body, bodyErr := json.Marshal(params)
	message, err := json.Marshal(guestv1.Notification{
		Jsonrpc: guestv1.VersionN20, Method: "container.exited", Params: body,
	})

	err = errors.Join(bodyErr, err, session.Send(message))
	if err != nil {
		t.Error(err)
	}

	synctest.Wait()
}

// The host has one session. Neither the end of the VM's port nor a connection
// that it accepted before that touches it.
func TestOneSession(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := boot(t)

		signedIn := 0
		machine.config.SignedIn = func() { signedIn++ }

		early := make(chan net.Conn, 1)

		go func() {
			conn, _ := machine.dial(t.Context())
			early <- conn
		}()

		guest, session := machine.up(t)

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
