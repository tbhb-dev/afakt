// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package control_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"log/slog"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/controlwire"
)

const (
	health     = "health"
	execMethod = "exec"
	okAnswer   = `{"jsonrpc":"2.0","id":"c_00000000000000000000000000",`
	exit7      = `{"type":"exit","code":7}`
	lost       = `{"type":"exit","lost":true}`
)

var (
	errFull   = errors.New("disk is full")
	errReset  = errors.New("reset by peer")
	errBroken = errors.New("broken pipe")
	errPicky  = errors.New(strings.Repeat("\x1b[2J", 1000))
)

// connect returns a client's connection to a real router in front of backend.
func connect(t *testing.T, backend *fakeBackend) net.Conn {
	t.Helper()

	router, err := control.NewRouter(backend, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}

	client, server := net.Pipe()
	done := make(chan struct{})

	go func() { router.Serve(t.Context(), server); close(done) }()

	t.Cleanup(func() { _ = client.Close(); <-done })

	return client
}

func execParams() guestv1.ExecParams {
	//nolint:exhaustruct_v5 // optional fields
	return guestv1.ExecParams{
		Id: "t1", Command: guestv1.Command{Args: []string{"sh"}}, Tunnel: control.TunnelIDs(),
	}
}

func TestCallResults(t *testing.T) {
	t.Parallel()

	var (
		backend  fakeBackend
		healthy  guestv1.HealthResult
		attached guestv1.AttachResult
		task     = "t1"
	)

	//nolint:exhaustruct_v5 // optional fields
	err := errors.Join(
		control.Call(t.Context(), connect(t, &backend), health, guestv1.HealthParams{}, &healthy),
		control.Call(t.Context(), connect(t, &backend), "signal",
			guestv1.SignalParams{TaskId: &task, Signal: "TERM"}, nil),
		control.Call(t.Context(), connect(t, &fakeBackend{tunnel: newTun()}), "attach",
			guestv1.AttachParams{TaskId: task, Tunnel: *control.TunnelIDs()}, &attached),
	)
	if err != nil || healthy.UptimeMs != 42 || backend.signals.Load() != 1 ||
		attached.NextOffset != 4 {
		t.Fatal(healthy, attached, err)
	}
}

func TestCallGuestError(t *testing.T) {
	t.Parallel()

	//nolint:exhaustruct_v5 // fixture
	conn := connect(t, &fakeBackend{execErr: &control.GuestError{
		Code: guestv1.ErrorCodeNotFound, Message: "no \x1b[2Jmain",
		Data: guestv1.ErrorData{Reason: "no_such_container"},
	}})
	err := control.Call(t.Context(), conn, execMethod, execParams(), nil)

	got, ok := errors.AsType[*control.Error](err)
	if !ok || got.Code != guestv1.ErrorCodeNotFound || got.Data.Reason != "no_such_container" ||
		got.Message != "no \x1b[2Jmain" || !printable(got) {
		t.Fatalf("%q", err)
	}
}

// replay is a connection whose other end has sent all that it ever will.
type replay struct {
	net.Conn

	from io.Reader
	sent int
}

func (r *replay) Read(data []byte) (int, error) { return r.from.Read(data) }

func (r *replay) Close() error { return nil }

func (r *replay) Write(data []byte) (int, error) {
	r.sent += len(data)

	return len(data), nil
}

func answered(message string) *replay {
	var data bytes.Buffer

	_ = controlwire.WriteMessage(&data, []byte(message))

	return &replay{Conn: nil, from: bytes.NewReader(data.Bytes()), sent: 0}
}

func TestCallRefusals(t *testing.T) {
	t.Parallel()

	for message, want := range map[string]string{
		okAnswer + `"result":{"uptime_ms":-1}}`:                   "HealthResult: invalid message",
		okAnswer + `"result":{"uptime_ms":1e-999999999}}`:         "answer is invalid",
		okAnswer + `"result":{"\u001b[2J":1}}`:                    "HealthResult: invalid message",
		okAnswer + `"error":{}}`:                                  "ErrorResponse: invalid message",
		strings.Replace(okAnswer, "00", "01", 1) + `"result":{}}`: "another request's id",
		strings.Replace(okAnswer, "00", "01", 1) +
			`"error":{"code":-32603,"message":"","data":{"reason":"a"}}}`: "another request's id",
	} {
		var result guestv1.HealthResult

		//nolint:exhaustruct_v5 // optional field
		err := control.Call(t.Context(), answered(message), health, guestv1.HealthParams{}, &result)
		if err == nil || !strings.Contains(err.Error(), want) || !printable(err) {
			t.Errorf("%s: %v, want %s", message, err, want)
		}
	}

	large := execParams()
	large.Command.Args = []string{strings.Repeat("x", controlwire.MaxMessage)}

	for method, params := range map[string]any{
		execMethod: large, "shutdown": nil, health: "\xff",
	} {
		checkUnsent(t, method, params)
	}
}

func checkUnsent(t *testing.T, method string, params any) {
	t.Helper()

	conn := answered(okAnswer + `"result":{}}`)

	err := control.Call(t.Context(), conn, method, params, nil)
	if err == nil || conn.sent != 0 || !errors.Is(err, control.ErrNotSent) ||
		method == execMethod && !strings.Contains(err.Error(), "the command is too large") {
		t.Errorf("%s: %v after %d bytes", method, err, conn.sent)
	}
}

func TestCallNoReply(t *testing.T) {
	t.Parallel()

	// A peer that sends something else hasn't closed the connection.
	other := &replay{Conn: nil, from: bytes.NewReader([]byte("HTTP/1.1")), sent: 0}

	//nolint:exhaustruct_v5 // optional field
	err := control.Call(t.Context(), other, health, guestv1.HealthParams{}, nil)
	if err == nil || errors.Is(err, control.ErrNoReply) {
		t.Error(err)
	}

	loopback := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0, Zone: ""}

	listener, err := net.ListenTCP("tcp", loopback)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = listener.Close() }()

	for _, linger := range []int{-1, 0} { // With 0, the end is a reset.
		go func() {
			peer, err := listener.AcceptTCP()
			if err != nil {
				return
			}

			_, _ = controlwire.ReadMessage(peer)
			_ = peer.SetLinger(linger)
			_ = peer.Close()
		}()

		conn, err := new(net.Dialer).DialContext(t.Context(), "tcp", listener.Addr().String())
		if err != nil {
			t.Error(err)

			return
		}

		//nolint:exhaustruct_v5 // optional field
		err = control.Call(t.Context(), conn, health, guestv1.HealthParams{}, nil)
		if !errors.Is(err, control.ErrNoReply) {
			t.Errorf("linger %d: %v", linger, err)
		}

		_ = conn.Close()
	}
}

// broken is a connection that its peer closed before the request.
type broken struct{ *replay }

func (broken) Write([]byte) (int, error) { return 0, errBroken }

func TestCallConnectionFails(t *testing.T) {
	t.Parallel()

	const (
		cut    = "the workload closed the connection in the middle of its answer"
		failed = "the connection to the workload failed: read message length: i/o timeout"
	)

	noReply := control.ErrNoReply.Error()

	for _, row := range []struct {
		sent string // by the workload, before err
		err  error
		want string
	}{
		{"", errReset, noReply},
		{"", errBroken, noReply},
		{"\x00\x00", io.EOF, cut},
		{"\x00\x00\x00\x4f", io.EOF, cut},
		{"\x00\x00\x00\x4f{", errReset, cut},
		{"", os.ErrDeadlineExceeded, failed},
		{"\x00\x00", os.ErrDeadlineExceeded, failed},
	} {
		from := io.MultiReader(strings.NewReader(row.sent), iotest.ErrReader(row.err))

		var conn net.Conn = &replay{Conn: nil, from: from, sent: 0}
		if errors.Is(row.err, errBroken) {
			conn = broken{&replay{Conn: nil, from: from, sent: 0}}
		}

		//nolint:exhaustruct_v5 // optional field
		err := control.Call(t.Context(), conn, health, guestv1.HealthParams{}, nil)
		if err == nil || err.Error() != row.want ||
			errors.Is(err, control.ErrNoReply) != (row.want == noReply) {
			t.Errorf("%q, then %v: %v, want %s", row.sent, row.err, err, row.want)
		}
	}
}

func TestCallEndedContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	conn := answered(okAnswer + `"result":{"exec_id":"t1","started":true}}`)

	err := control.Call(ctx, conn, execMethod, execParams(), nil)
	if !errors.Is(err, context.Canceled) || conn.sent != 0 {
		t.Errorf("%v after %d bytes", err, conn.sent)
	}
}

// The largest request arrives whole, and one more byte is refused.
func TestCallLargest(t *testing.T) {
	t.Parallel()

	const header = 4 // before each message

	small := answered(okAnswer + `"result":{"exec_id":"t1","started":true}}`)

	err := control.Call(t.Context(), small, execMethod, execParams(), nil)
	if err != nil {
		t.Fatal(err)
	}

	params := execParams()
	params.Command.Args[0] += strings.Repeat("x", controlwire.MaxMessage+header-small.sent)

	var started guestv1.ExecResult

	conn := connect(t, &fakeBackend{tunnel: newTun()}) //nolint:exhaustruct_v5 // fixture

	err = control.Call(t.Context(), conn, execMethod, params, &started)
	if err != nil || !started.Started {
		t.Error(started, err)
	}

	params.Command.Args[0] += "x"

	err = control.Call(t.Context(), small, execMethod, params, nil)
	if err == nil || !errors.Is(err, control.ErrNotSent) ||
		!strings.Contains(err.Error(), "the command is too large") {
		t.Error(err)
	}
}

// picky is a result that no answer fits. Its error is long and has escapes.
type picky struct{}

func (*picky) UnmarshalJSON([]byte) error { return errPicky }

func TestCallResultError(t *testing.T) {
	t.Parallel()

	conn := answered(okAnswer + `"result":{"uptime_ms":42}}`)

	//nolint:exhaustruct_v5 // optional field
	err := control.Call(t.Context(), conn, health, guestv1.HealthParams{}, new(picky))
	if err == nil || !printable(err) || len(err.Error()) > 300 {
		t.Errorf("%q", err)
	}
}

// open starts a command, or attaches to one, on a real router. The context of
// that call has ended when open returns, which has no effect on the stream.
func open(t *testing.T, method string, params any, tunnel *fakeTunnel) *control.Stream {
	t.Helper()

	conn := connect(t, &fakeBackend{tunnel: tunnel}) //nolint:exhaustruct_v5 // fixture
	ctx, cancel := context.WithCancel(t.Context())

	err := control.Call(ctx, conn, method, params, nil)

	cancel()

	if err != nil {
		t.Fatal(err)
	}

	return control.NewStream(conn)
}

// echo sends the input back as output, and each terminal size as error output.
// It exits with 7 at the end of the input.
func echo(tunnel *fakeTunnel) {
	for frame := range tunnel.in {
		switch frame.Channel { //nolint:exhaustive // the others are output
		case controlwire.Input:
			tunnel.out <- controlwire.Frame{Channel: controlwire.Output, Payload: frame.Payload}
		case controlwire.WindowSize:
			tunnel.out <- controlwire.Frame{Channel: controlwire.ErrorOutput, Payload: frame.Payload}
		case controlwire.EndOfInput:
			tunnel.out <- controlwire.Frame{Channel: controlwire.Status, Payload: []byte(exit7)}

			return
		}
	}
}

// slowly is a reader that takes an hour for each frame.
type slowly struct{ bytes.Buffer }

func (s *slowly) Write(data []byte) (int, error) {
	time.Sleep(time.Hour)

	return s.Buffer.Write(data) //nolint:wrapcheck // never fails
}

func TestStreamSlowReader(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		tunnel := newTun()
		stream := open(t, execMethod, execParams(), tunnel)
		input := bytes.Repeat([]byte("0123456789"), 40*controlwire.MaxPayload/10)

		synctest.Wait() // The end of the call's context has had its chance.

		go echo(tunnel)

		go func() {
			err := stream.Resize(guestv1.TtySize{Width: 80, Height: 24})
			count, writeErr := stream.Write(input)

			err = errors.Join(err, writeErr, stream.CloseWrite())
			if count != len(input) || err != nil {
				t.Error(count, err)
			}
		}()

		var out, stderr slowly

		code, err := stream.Copy(&out, &stderr)
		if err != nil || code != 7 || !bytes.Equal(out.Bytes(), input) ||
			stderr.String() != `{"height":24,"width":80}` {
			t.Fatal(code, out.Len(), stderr.String(), err)
		}
	})
}

// A command that takes no input still has output, and an exit code or none.
func TestStreamRefusedInput(t *testing.T) {
	t.Parallel()

	attach := guestv1.AttachParams{ //nolint:exhaustruct_v5 // optional field
		TaskId: "t1", Tunnel: *control.TunnelIDs(),
	}

	for _, row := range []struct {
		method string
		params any
		status string
		code   int
		err    error
	}{
		{execMethod, execParams(), exit7, 7, nil},
		{"attach", attach, exit7, 7, nil},
		{execMethod, execParams(), lost, 0, control.ErrStatusLost},
		{execMethod, execParams(), "", 0, control.ErrLost}, // The stream ends early.
	} {
		tunnel := newTun()
		tunnel.refused = io.ErrClosedPipe
		stream := open(t, row.method, row.params, tunnel)

		_, err := stream.Write(make([]byte, 3*controlwire.MaxPayload))
		if err != nil {
			t.Error(err)
		}

		tunnel.out <- controlwire.Frame{Channel: controlwire.Output, Payload: []byte("out")}

		if row.status != "" {
			tunnel.out <- controlwire.Frame{Channel: controlwire.Status, Payload: []byte(row.status)}
		}

		close(tunnel.out)

		var out bytes.Buffer

		code, err := stream.Copy(&out, io.Discard)
		if code != row.code || !errors.Is(err, row.err) || out.String() != "out" {
			t.Errorf("%s %s: %d %q %v", row.method, row.status, code, out.String(), err)
		}
	}
}

// A new size waits for one frame of a long Write at most, and Close ends both.
func TestStreamResizeDuringWrite(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		client, server := net.Pipe()
		stream := control.NewStream(client)
		written := make(chan error, 1)

		go func() {
			_, err := stream.Write(make([]byte, 5*controlwire.MaxPayload))
			written <- err
		}()

		synctest.Wait()

		go func() { _ = stream.Resize(guestv1.TtySize{Width: 80, Height: 24}) }()

		synctest.Wait()

		channels := make([]controlwire.Channel, 0, 3)

		for range cap(channels) {
			frame, err := controlwire.ReadInput(server)
			if err != nil {
				t.Fatal(err)
			}

			channels = append(channels, frame.Channel)
		}

		if !slices.Contains(channels, controlwire.WindowSize) {
			t.Error("the size waits for the whole input", channels)
		}

		_ = stream.Close()

		_, err := stream.Copy(io.Discard, io.Discard)
		if <-written == nil || stream.CloseWrite() == nil || !errors.Is(err, control.ErrLost) ||
			!errors.Is(err, io.ErrClosedPipe) {
			t.Error("a closed stream still works:", err)
		}
	})
}

// full is a disk without space.
type full struct{}

func (full) Write([]byte) (int, error) { return 0, errFull }

func TestStreamRefusals(t *testing.T) {
	t.Parallel()

	for _, row := range []struct {
		channel controlwire.Channel
		payload string
		want    string
	}{
		{controlwire.Status, `{"type":"truncated","missed_bytes":1}`, "a status other than exit"},
		{controlwire.Status, `{"type":"exit"}`, "code is absent"},
		{controlwire.Status, `{"type":"exit","code":256}`, "ExecStatus: invalid message"},
		{controlwire.Status, `{"type":"\u001b[2J"}`, "ExecStatus: invalid message"},
		{controlwire.Input, "in", "malformed frame"},
		{controlwire.ErrorOutput, "err", errFull.Error()},
	} {
		var data bytes.Buffer

		frame := controlwire.Frame{Channel: row.channel, Payload: []byte(row.payload)}
		_ = controlwire.WriteFrame(&data, frame)
		conn := &replay{Conn: nil, from: &data, sent: 0}

		_, err := control.NewStream(conn).Copy(io.Discard, full{})
		if err == nil || !strings.Contains(err.Error(), row.want) || !printable(err) ||
			errors.Is(err, control.ErrLost) {
			t.Errorf("%d %s: %v, want %s", row.channel, row.payload, err, row.want)
		}
	}
}

func TestCallContext(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		client, server := net.Pipe()

		go func() { _, _ = controlwire.ReadMessage(server) }() // and never answer

		ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
		defer cancel()

		start := time.Now()

		//nolint:exhaustruct_v5 // optional field
		err := control.Call(ctx, client, health, guestv1.HealthParams{}, nil)
		if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, control.ErrNoReply) ||
			time.Since(start) != time.Hour {
			t.Error(err, time.Since(start))
		}

		_, err = client.Write([]byte("x"))
		if !errors.Is(err, io.ErrClosedPipe) {
			t.Error("the connection is still open:", err)
		}
	})
}

// printable reports whether the text of err is safe for a terminal.
func printable(err error) bool {
	hidden := func(char rune) bool { return !strconv.IsGraphic(char) }

	return !strings.ContainsFunc(err.Error(), hidden)
}

// Whatever a workload sends, no error has a control character, and no success
// comes without a result.
func FuzzCall(f *testing.F) {
	f.Fuzz(func(t *testing.T, data []byte) {
		conn := &replay{Conn: nil, from: bytes.NewReader(data), sent: 0}
		result := guestv1.HealthResult{UptimeMs: -1} //nolint:exhaustruct_v5 // optional field

		//nolint:exhaustruct_v5 // optional field
		err := control.Call(t.Context(), conn, health, guestv1.HealthParams{}, &result)
		if err != nil && !printable(err) {
			t.Fatalf("%q", err)
		}

		if err == nil && result.UptimeMs < 0 {
			t.Fatal("neither a result nor an error")
		}
	})
}

// Whatever a workload sends as output, no error has a control character, and an
// exit code comes only from a status.
func FuzzStream(f *testing.F) {
	f.Fuzz(func(t *testing.T, data []byte) {
		conn := &replay{Conn: nil, from: bytes.NewReader(data), sent: 0}

		code, err := control.NewStream(conn).Copy(io.Discard, io.Discard)
		if err != nil {
			if code != 0 || !printable(err) {
				t.Fatalf("%d %q", code, err)
			}

			return
		}

		var (
			frame  controlwire.Frame
			status guestv1.ExecStatus
		)

		for rest := bytes.NewReader(data); err == nil && frame.Channel != controlwire.Status; {
			frame, err = controlwire.ReadOutput(rest)
		}

		err = errors.Join(err, json.Unmarshal(frame.Payload, &status))
		if err != nil || status.Code == nil || *status.Code != code {
			t.Fatalf("exit code %d from %q: %v", code, frame.Payload, err)
		}
	})
}
