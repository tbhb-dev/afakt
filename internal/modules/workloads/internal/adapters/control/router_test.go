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
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/controlwire"
)

// errNoAnswer is what a backend can wrap around the reason of a call.
var errNoAnswer = errors.New("no answer from the guest")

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
	in, out chan controlwire.Frame
	closed  chan struct{}
	once    sync.Once
	endIn   atomic.Bool
	refused error // of WriteFrame
	ended   error // of ReadFrame once out is closed
}

func (f *fakeTunnel) ReadFrame() (controlwire.Frame, error) {
	select {
	case frame, ok := <-f.out:
		if !ok {
			return controlwire.Frame{}, f.ended
		}

		return frame, nil
	case <-f.closed:
		return controlwire.Frame{}, io.ErrClosedPipe
	}
}

func (f *fakeTunnel) WriteFrame(frame controlwire.Frame) error {
	if f.refused != nil {
		return f.refused
	}

	f.endIn.Store(f.endIn.Load() || frame.Channel == controlwire.EndOfInput)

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
	_ = controlwire.WriteMessage(client, []byte(reqPrefix+body))

	reply, err := controlwire.ReadMessage(client)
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
		return fmt.Errorf("exec: %w", &control.GuestError{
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
			fmt.Errorf("%w: %w", errNoAnswer, context.DeadlineExceeded),
			`control error -32005 deadline_exceeded: "timeout"`, "",
		},
		{
			fmt.Errorf("%w: %w", control.ErrCallNotSent, control.ErrSessionEnded),
			`control error -32006 not_sent: "call not sent to the guest"`, "",
		},
		{fmt.Errorf("%w: %w", errNoAnswer, control.ErrSessionEnded), lost, ""},
		{errors.Join(context.Canceled, control.ErrGuestLost), lost, ""},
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

	for _, frame := range []controlwire.Frame{
		{Channel: controlwire.Input, Payload: []byte("hi")},
		{Channel: controlwire.WindowSize, Payload: []byte(`{"width":80,"height":24}`)},
		{Channel: controlwire.EndOfInput, Payload: []byte{byte(controlwire.Input)}},
	} {
		_ = controlwire.WriteFrame(conn, frame)

		got := <-tun.in
		if got.Channel != frame.Channel || !bytes.Equal(got.Payload, frame.Payload) {
			t.Fatalf("in: %+v != %+v", got, frame)
		}
	}

	outFrames := []controlwire.Frame{
		{Channel: controlwire.Output, Payload: []byte("out")},
		{Channel: controlwire.ErrorOutput, Payload: []byte("err")},
		{Channel: controlwire.Status, Payload: []byte(`{"type":"exit","code":0}`)},
	}
	tun.out <- outFrames[0]

	tun.out <- outFrames[1]

	tun.out <- outFrames[2]

	close(tun.out)

	for _, want := range outFrames {
		got, err := controlwire.ReadOutput(conn)
		if err != nil || got.Channel != want.Channel || !bytes.Equal(got.Payload, want.Payload) {
			t.Fatalf("out: %+v %v != %+v", got, err, want)
		}
	}

	_, err := controlwire.ReadOutput(conn)
	if !errors.Is(err, io.EOF) {
		t.Fatalf("want EOF, got %v", err)
	}
}

func newTun() *fakeTunnel {
	//nolint:exhaustruct_v5 // zero values
	return &fakeTunnel{
		in: make(chan controlwire.Frame, 4), out: make(chan controlwire.Frame, 4),
		closed: make(chan struct{}), ended: io.EOF,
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
func expect(t *testing.T, conn net.Conn, channel controlwire.Channel, payload string) {
	t.Helper()

	got, err := controlwire.ReadOutput(conn)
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
		_ = controlwire.WriteFrame(
			conn,
			controlwire.Frame{Channel: controlwire.Input, Payload: []byte("hi")},
		)
	}

	tun.out <- controlwire.Frame{Channel: controlwire.Output, Payload: []byte("out")}

	expect(t, conn, controlwire.Output, "out")

	_ = conn.Close()

	<-done
}

// Safety: output that the guest gave up never ends in an exit code. The client
// learns that the status is lost.
func TestRouterLostOutput(t *testing.T) {
	t.Parallel()

	tun := newTun()
	tun.ended = fmt.Errorf("%w: missing exit status", control.ErrOutputLost)
	//nolint:exhaustruct_v5 // fixture
	conn, _, done := serve(t.Context(), &fakeBackend{tunnel: tun}, execReq+`,`+tunJ+`}}`)

	defer func() { _ = conn.Close() }()

	tun.out <- controlwire.Frame{Channel: controlwire.Output, Payload: []byte("out")}

	close(tun.out)

	var out bytes.Buffer

	code, err := control.NewStream(conn).Copy(&out, io.Discard)
	if code != 0 || !errors.Is(err, control.ErrStatusLost) || out.String() != "out" {
		t.Errorf("%d %q %v", code, out.String(), err)
	}

	<-done
}

// Liveness: a command whose stream the guest never opened gets no input, and
// could wait for it forever. So the client's connection ends at once.
func TestRouterStreamNotOpened(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		tun := newTun()
		tun.refused = control.ErrNotOpened
		//nolint:exhaustruct_v5 // fixture
		conn, _, done := serve(ctx, &fakeBackend{tunnel: tun}, execReq+`,`+tunJ+`}}`)

		defer func() { _ = conn.Close() }()

		_ = controlwire.WriteFrame(conn, controlwire.Frame{
			Channel: controlwire.Input, Payload: []byte("hi"),
		})

		synctest.Wait()

		select {
		case <-done:
		default:
			t.Error("the router still serves a command that gets no input")
		}
	})
}

func TestRouterPausedReader(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		tun := newTun()
		//nolint:exhaustruct_v5 // fixture
		conn, _, done := serve(t.Context(), &fakeBackend{tunnel: tun}, execReq+`,`+tunJ+`}}`)
		_ = conn.SetDeadline(time.Time{})
		chunk := strings.Repeat("x", controlwire.MaxPayload)

		go func() {
			for range 32 {
				tun.out <- controlwire.Frame{Channel: controlwire.Output, Payload: []byte(chunk)}
			}

			tun.out <- controlwire.Frame{Channel: controlwire.Status, Payload: []byte(`{"type":"exit","code":0}`)}

			close(tun.out)
		}()

		for range 32 {
			time.Sleep(time.Hour)
			expect(t, conn, controlwire.Output, chunk)
		}

		expect(t, conn, controlwire.Status, `{"type":"exit","code":0}`)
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

	_ = controlwire.WriteMessage(conn, []byte(reqPrefix+execReq+`,`+tunJ+`}}`))
	_, _ = controlwire.ReadMessage(conn)
	_ = controlwire.WriteFrame(
		conn,
		controlwire.Frame{Channel: controlwire.Input, Payload: []byte("hi")},
	)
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
		chunk := bytes.Repeat([]byte("x"), controlwire.MaxPayload)
		for range cap(tun.out) + 1 { // The router has taken one.
			tun.out <- controlwire.Frame{Channel: controlwire.Output, Payload: chunk}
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
