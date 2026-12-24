// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package control_test

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

const (
	reqPrefix = `{"jsonrpc":"2.0","id":"c_01JFQ3K6Y8T2M4N6P8R0S2V4W6","method":"`
	tunJ      = `"tunnel":{"id":"t_01JFQ3K7A1B2C3D4E5F6G7H8J9","input_id":"t_01JFQ3K7A1B2C3D4E5F6G7H8JA"}`
	execReq   = `exec","params":{"id":"t1","command":{"args":["sh"]}`
	leavesOp  = "leaves"
)

type fakeTunnel struct {
	in, out chan shared.Frame
	closed  chan struct{}
	once    sync.Once
	endIn   atomic.Bool
	lost    error // of ReadFrame once out is closed, in place of io.EOF
	refused error // of WriteFrame
}

func (f *fakeTunnel) ReadFrame() (shared.Frame, error) {
	select {
	case frame, ok := <-f.out:
		if !ok {
			return shared.Frame{}, cmp.Or(f.lost, io.EOF)
		}

		return frame, nil
	case <-f.closed:
		return shared.Frame{}, io.ErrClosedPipe
	}
}

func (f *fakeTunnel) WriteFrame(frame shared.Frame) error {
	if f.refused != nil {
		return f.refused
	}

	f.endIn.Store(f.endIn.Load() || frame.Channel == shared.EndOfInput)

	f.in <- frame

	return nil
}

func (f *fakeTunnel) Close() error {
	f.once.Do(func() { close(f.closed) })

	return nil
}

type fakeBackend struct {
	signals atomic.Int32
	tunnel  *fakeTunnel
	execErr error
	log     bytes.Buffer
}

//nolint:ireturn // implements control.Backend
func (b *fakeBackend) Exec(
	_ context.Context, params guestv1.ExecParams,
) (guestv1.ExecResult, control.Tunnel, error) {
	if params.Tunnel != nil && b.execErr == nil {
		return guestv1.ExecResult{ExecId: params.Id, Started: true}, b.tunnel, nil
	}

	return guestv1.ExecResult{ExecId: params.Id, Started: true}, nil, b.execErr
}

//nolint:ireturn // implements control.Backend
func (b *fakeBackend) Attach(
	_ context.Context, _ guestv1.AttachParams,
) (guestv1.AttachResult, control.Tunnel, error) {
	return guestv1.AttachResult{NextOffset: 4, Exited: false}, b.tunnel, nil
}

func (b *fakeBackend) Signal(
	_ context.Context, _ guestv1.SignalParams,
) (guestv1.SignalResult, error) {
	b.signals.Add(1)

	return guestv1.SignalResult{}, nil
}

func (b *fakeBackend) Health(
	_ context.Context, _ guestv1.HealthParams,
) (guestv1.HealthResult, error) {
	return guestv1.HealthResult{UptimeMs: 42}, nil //nolint:exhaustruct_v5 // optional field
}

func serve(
	ctx context.Context, backend *fakeBackend, body string,
) (net.Conn, string, chan struct{}) {
	router, err := control.NewRouter(backend, slog.New(slog.NewTextHandler(&backend.log, nil)))
	if err != nil || router == nil {
		panic(err)
	}

	router.WriteTimeout = 60 * time.Millisecond
	client, server := net.Pipe()
	done := make(chan struct{})

	go func() { router.Serve(ctx, server); close(done) }()

	_ = client.SetDeadline(time.Now().Add(time.Second))
	_ = shared.WriteMessage(client, []byte(reqPrefix+body))

	reply, err := shared.ReadMessage(client)
	if err != nil {
		panic(err)
	}

	return client, string(reply), done
}

func TestRouterAuthAndCalls(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	client, server := net.Pipe()
	go control.Authenticate(server, make([]byte, control.KeySize), func(net.Conn, byte) {})

	_, _ = client.Write(append(bytes.Repeat([]byte{1}, control.KeySize), control.CommandOp))

	_, err := client.Read(make([]byte, 1))
	if !errors.Is(err, io.EOF) {
		t.Fatalf("wrong key not closed: %v", err)
	}

	_ = client.Close()

	var backend fakeBackend

	for _, row := range []struct {
		body string
		err  error
		want string
	}{
		{`container.create","params":{}}`, nil, "container.create"},
		{`shutdown","params":{}}`, nil, "shutdown"},
		{`syncClock","params":{}}`, nil, "syncClock"},
		{`$/cancelRequest","params":{}}`, nil, "$/cancelRequest"},
		{`health","params":{}}`, nil, `"uptime_ms":42`},
		{`signal","params":{"task_id":"t1","signal":"TERM"}}`, nil, `{}`},
		{`signal","params":{"signal":"TERM"}}`, nil, "-32602"},
		{execReq + `}}`, nil, `"started":true`},
		{execReq + `}}`, context.DeadlineExceeded, "-32005"},
		{execReq + `}}`, context.Canceled, "-32006"},
		{execReq + `}}`, io.ErrUnexpectedEOF, "-32603"},
	} {
		backend.execErr = row.err
		conn, reply, _ := serve(ctx, &backend, row.body)
		_ = conn.Close()

		if !strings.Contains(reply, row.want) {
			t.Fatalf("%s(%v): %s want %s", row.body, row.err, reply, row.want)
		}
	}
}

func TestRouterFramesUnchanged(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	tun := newTun()
	//nolint:exhaustruct_v5 // fixture
	conn, _, _ := serve(ctx, &fakeBackend{tunnel: tun}, execReq+`,`+tunJ+`}}`)

	defer func() { _ = conn.Close() }()

	_ = conn.SetDeadline(time.Time{})

	for _, frame := range []shared.Frame{
		{Channel: shared.Input, Payload: []byte("hi")},
		{Channel: shared.WindowSize, Payload: []byte(`{"width":80,"height":24}`)},
		{Channel: shared.EndOfInput, Payload: []byte{byte(shared.Input)}},
	} {
		_ = shared.WriteFrame(conn, frame)

		got := <-tun.in
		if got.Channel != frame.Channel || !bytes.Equal(got.Payload, frame.Payload) {
			t.Fatalf("in: %+v != %+v", got, frame)
		}
	}

	outFrames := []shared.Frame{
		{Channel: shared.Output, Payload: []byte("out")},
		{Channel: shared.ErrorOutput, Payload: []byte("err")},
		{Channel: shared.Status, Payload: []byte(`{"type":"exit","code":0}`)},
	}
	tun.out <- outFrames[0]

	tun.out <- outFrames[1]

	tun.out <- outFrames[2]

	close(tun.out)

	for _, want := range outFrames {
		got, err := shared.ReadOutput(conn)
		if err != nil || got.Channel != want.Channel || !bytes.Equal(got.Payload, want.Payload) {
			t.Fatalf("out: %+v %v != %+v", got, err, want)
		}
	}

	_, err := shared.ReadOutput(conn)
	if !errors.Is(err, io.EOF) {
		t.Fatalf("want EOF, got %v", err)
	}
}

func newTun() *fakeTunnel {
	//nolint:exhaustruct_v5 // zero values
	return &fakeTunnel{
		in: make(chan shared.Frame, 4), out: make(chan shared.Frame, 4),
		closed: make(chan struct{}),
	}
}

func TestRouterLifecycle(t *testing.T) {
	t.Parallel()
	checkLifecycle(t, leavesOp)
	checkLifecycle(t, "ends")
}

func checkLifecycle(t *testing.T, mode string) {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	tun := newTun()
	backend := fakeBackend{tunnel: tun} //nolint:exhaustruct_v5 // fixture
	conn, _, done := serve(ctx, &backend, `attach","params":{"task_id":"t1",`+tunJ+`}}`)

	defer func() { _ = conn.Close() }()

	if mode == leavesOp {
		_ = conn.Close()
	} else {
		cancel()
	}

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatalf("%s: router did not stop", mode)
	}

	if mode == leavesOp && (tun.endIn.Load() || backend.signals.Load() != 0) {
		t.Fatal("disconnect ended or signaled command")
	}
}

func TestRouterErrors(t *testing.T) {
	t.Parallel()

	missing := guestconn.GuestError{
		Code: guestv1.ErrorCodeNotFound, Message: "no \x1b[2J", // clears a terminal
		Data: guestv1.ErrorData{Reason: "no_such_container"},
	}
	lost := fmt.Errorf("%w: %w", guestconn.ErrNoAnswer, guestconn.ErrSessionEnded)

	for _, row := range []struct {
		err          error
		want, logged string
	}{
		{&missing, `-32001 no_such_container: "no \x1b[2J"`, ""},
		{lost, `-32006 unavailable: "guest connection lost"`, ""},
		{io.ErrNoProgress, `-32603 internal: "internal error"`, io.ErrNoProgress.Error()},
	} {
		backend := fakeBackend{execErr: row.err} //nolint:exhaustruct_v5 // fixture
		_, reply, done := serve(t.Context(), &backend, execReq+`}}`)
		<-done

		var response guestv1.ErrorResponse

		err := json.Unmarshal([]byte(reply), &response)
		got := (*control.Error)(&response.Error).Error()
		log := backend.log.String()

		if err != nil || got != "control error "+row.want || !strings.Contains(log, row.logged) ||
			(row.logged == "") != (log == "") {
			t.Errorf("%v: got %s, log %q, %v", row.err, got, log, err)
		}
	}
}

// expect reads the next frame of a command's output.
func expect(t *testing.T, conn net.Conn, channel shared.Channel, payload string) {
	t.Helper()

	got, err := shared.ReadOutput(conn)
	if err != nil || got.Channel != channel || string(got.Payload) != payload {
		t.Errorf("got %d %.40q, want %d %.40q: %v", got.Channel, got.Payload, channel, payload, err)
	}
}

// A lost session doesn't look like the end of its command, and input that
// nobody takes doesn't end the output.
func TestRouterLostSession(t *testing.T) {
	t.Parallel()

	for _, status := range []string{`{"type":"exit","lost":true}`, `{"type":"exit","code":0}`} {
		tun := newTun()
		tun.lost, tun.refused = guestconn.ErrSessionEnded, guestconn.ErrNotOpened
		backend := fakeBackend{tunnel: tun} //nolint:exhaustruct_v5 // fixture
		conn, _, done := serve(t.Context(), &backend, execReq+`,`+tunJ+`}}`)
		exits := strings.Contains(status, "code")

		for range 2 {
			_ = shared.WriteFrame(conn, shared.Frame{Channel: shared.Input, Payload: []byte("hi")})
		}

		tun.out <- shared.Frame{Channel: shared.Output, Payload: []byte("out")}

		if exits {
			tun.out <- shared.Frame{Channel: shared.Status, Payload: []byte(status)}
		}

		close(tun.out)
		expect(t, conn, shared.Output, "out")
		expect(t, conn, shared.Status, status)

		_, err := shared.ReadOutput(conn)
		<-done

		log := backend.log.String()
		if !errors.Is(err, io.EOF) || strings.Count(log, "input lost") != 1 ||
			strings.Contains(log, guestconn.ErrSessionEnded.Error()) == exits {
			t.Errorf("after %s: %v, log %s", status, err, log)
		}
	}
}

func TestRouterPausedReader(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		tun := newTun()
		//nolint:exhaustruct_v5 // fixture
		conn, _, done := serve(t.Context(), &fakeBackend{tunnel: tun}, execReq+`,`+tunJ+`}}`)
		_ = conn.SetDeadline(time.Time{})
		chunk := strings.Repeat("x", shared.MaxPayload)

		go func() {
			for range 32 {
				tun.out <- shared.Frame{Channel: shared.Output, Payload: []byte(chunk)}
			}

			tun.out <- shared.Frame{Channel: shared.Status, Payload: []byte(`{"type":"exit","code":0}`)}

			close(tun.out)
		}()

		for range 32 {
			time.Sleep(time.Hour)
			expect(t, conn, shared.Output, chunk)
		}

		expect(t, conn, shared.Status, `{"type":"exit","code":0}`)
		<-done
	})
}
