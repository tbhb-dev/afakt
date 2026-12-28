// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package control_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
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
	// patience is for a busy machine. No test waits for it.
	patience = 10 * time.Second
	// clientKey tells TestRouterKilledClient that it's the client.
	clientKey = "AFAKT_CONTROL_TEST_CLIENT"
)

type fakeTunnel struct {
	in, out chan shared.Frame
	closed  chan struct{}
	once    sync.Once
	endIn   atomic.Bool
	refused error // of WriteFrame
}

func (f *fakeTunnel) ReadFrame() (shared.Frame, error) {
	select {
	case frame, ok := <-f.out:
		if !ok {
			return shared.Frame{}, io.EOF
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
	logs    bytes.Buffer // read it once the reply is here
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
	router, err := control.NewRouter(backend, slog.New(slog.NewTextHandler(&backend.logs, nil)))
	if err != nil || router == nil {
		panic(err)
	}

	router.WriteTimeout = patience
	client, server := net.Pipe()
	done := make(chan struct{})

	go func() { router.Serve(ctx, server); close(done) }()

	_ = client.SetDeadline(time.Now().Add(patience))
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

func TestRouterErrors(t *testing.T) {
	t.Parallel()

	failed := func(code guestv1.ErrorCode, reason, message string) error {
		return fmt.Errorf("exec: %w", &guestconn.GuestError{
			Code: code, Message: message, Data: guestv1.ErrorData{Reason: reason},
		})
	}
	lost := `control error -32006 unavailable: "guest connection lost"`

	for _, row := range []struct {
		err       error
		want, log string // log is empty for an error that isn't internal
	}{
		{
			failed(guestv1.ErrorCodeNotFound, "no_such_container", "no \x1b[2Jmain"),
			`control error -32001 no_such_container: "no \x1b[2Jmain"`, "",
		},
		{
			failed(guestv1.ErrorCodeInternal, "disk_full", "no space left"),
			`control error -32603 disk_full: "no space left"`, "no space left",
		},
		{
			fmt.Errorf("%w: %w", guestconn.ErrNoAnswer, context.DeadlineExceeded),
			`control error -32005 deadline_exceeded: "timeout"`, "",
		},
		{
			fmt.Errorf("%w: %w", guestconn.ErrNotSent, guestconn.ErrSessionEnded),
			`control error -32006 not_sent: "call not sent to the guest"`, "",
		},
		{fmt.Errorf("%w: %w", guestconn.ErrNoAnswer, guestconn.ErrSessionEnded), lost, ""},
		{errors.Join(context.Canceled, guestconn.ErrLost), lost, ""},
		{io.ErrUnexpectedEOF, `control error -32603 internal: "internal error"`, "unexpected EOF"},
	} {
		backend := fakeBackend{execErr: row.err} //nolint:exhaustruct_v5 // fixture
		conn, reply, _ := serve(t.Context(), &backend, execReq+`}}`)
		_ = conn.Close()

		var got guestv1.ErrorResponse

		err := json.Unmarshal([]byte(reply), &got)
		if text := (*control.Error)(&got.Error).Error(); err != nil || text != row.want {
			t.Errorf("got %s, want %s: %v", text, row.want, err)
		}

		logged := backend.logs.String()
		if (logged != "") != (row.log != "") || !strings.Contains(logged, row.log) ||
			row.log != "" && !strings.Contains(logged, "method=exec") {
			t.Errorf("%v: log %q, want %q", row.err, logged, row.log)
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

// expect reads the next frame of a command's output.
func expect(t *testing.T, conn net.Conn, channel shared.Channel, payload string) {
	t.Helper()

	got, err := shared.ReadOutput(conn)
	if err != nil || got.Channel != channel || string(got.Payload) != payload {
		t.Errorf("got %d %.40q, want %d %.40q: %v", got.Channel, got.Payload, channel, payload, err)
	}
}

// Input that nobody takes doesn't end the output.
func TestRouterRefusedInput(t *testing.T) {
	t.Parallel()

	tun := newTun()
	tun.refused = io.ErrClosedPipe
	//nolint:exhaustruct_v5 // fixture
	conn, _, done := serve(t.Context(), &fakeBackend{tunnel: tun}, execReq+`,`+tunJ+`}}`)

	for range 2 {
		_ = shared.WriteFrame(conn, shared.Frame{Channel: shared.Input, Payload: []byte("hi")})
	}

	tun.out <- shared.Frame{Channel: shared.Output, Payload: []byte("out")}

	expect(t, conn, shared.Output, "out")

	_ = conn.Close()

	<-done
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

// Each client is a process of its own, because only the system closes the
// connection of one that's killed.
func TestRouterKilledClient(t *testing.T) {
	if os.Getenv(clientKey) != "" {
		stallClient(t)

		return
	}

	t.Chdir(t.TempDir()) // A socket's path has to be short.
	killClient(t, nil)
	killClient(t, io.ErrClosedPipe)
}

// stallClient starts a command, sends it input, and never reads its output.
func stallClient(t *testing.T) {
	t.Helper()

	conn, err := new(net.Dialer).DialContext(t.Context(), "unix", "control")
	if err != nil {
		t.Error(err)

		return
	}

	_ = shared.WriteMessage(conn, []byte(reqPrefix+execReq+`,`+tunJ+`}}`))
	_, _ = shared.ReadMessage(conn)
	_ = shared.WriteFrame(conn, shared.Frame{Channel: shared.Input, Payload: []byte("hi")})
	_, _ = os.Stdout.WriteString("ready")
	_, _ = io.Copy(io.Discard, os.Stdin) // Wait for the end of the test at most.
}

// startClient returns the router's end of the client's connection, and what the
// client prints once it has sent its input.
func startClient(t *testing.T) (*exec.Cmd, *net.UnixConn, io.Reader) {
	t.Helper()

	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: "control", Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = listener.Close() }()

	program, _ := os.Executable()
	// #nosec G204 -- The test runs itself.
	client := exec.CommandContext(t.Context(), program, "-test.run=^TestRouterKilledClient$")

	client.Env = append(os.Environ(), clientKey+"=1")
	_, inErr := client.StdinPipe()
	stdout, outErr := client.StdoutPipe()

	err = errors.Join(inErr, outErr, client.Start(), listener.SetDeadline(time.Now().Add(patience)))
	if err != nil {
		t.Fatal(err)
	}

	conn, err := listener.AcceptUnix()
	if err != nil {
		t.Fatal(err)
	}

	return client, conn, stdout
}

// killClient kills a client while the output waits for it. If refused is set,
// the command takes no input and is silent instead.
func killClient(t *testing.T, refused error) {
	t.Helper()

	client, conn, stdout := startClient(t)
	_ = conn.SetWriteBuffer(1) // The first frame of output doesn't fit.

	tun, done := newTun(), make(chan struct{})
	tun.refused = refused

	//nolint:exhaustruct_v5 // fixture
	router, err := control.NewRouter(&fakeBackend{tunnel: tun}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}

	go func() { router.Serve(t.Context(), conn); close(done) }()

	_, _ = io.ReadFull(stdout, make([]byte, len("ready")))

	if refused == nil {
		chunk := bytes.Repeat([]byte("x"), shared.MaxPayload)
		for range cap(tun.out) + 1 { // The router has taken one.
			tun.out <- shared.Frame{Channel: shared.Output, Payload: chunk}
		}
	}

	_ = client.Process.Kill()
	_ = client.Wait()

	select {
	case <-done: // The router's goroutines have ended too.
	case <-time.After(patience):
		t.Fatalf("router still serves a killed client, refused input: %v", refused)
	}

	select {
	case <-tun.closed:
	default:
		t.Error("the command's tunnel is still open")
	}

	if !errors.Is(conn.Close(), net.ErrClosed) {
		t.Error("the connection is still open")
	}
}
