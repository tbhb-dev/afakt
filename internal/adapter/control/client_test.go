// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package control_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

const (
	health   = "health"
	okAnswer = `{"jsonrpc":"2.0","id":"c_00000000000000000000000000",`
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
	conn := connect(t, &fakeBackend{execErr: &guestconn.GuestError{
		Code: guestv1.ErrorCodeNotFound, Message: "no \x1b[2Jmain",
		Data: guestv1.ErrorData{Reason: "no_such_container"},
	}})
	err := control.Call(t.Context(), conn, "exec", execParams(), nil)

	got, ok := errors.AsType[*control.Error](err)
	if !ok || got.Code != guestv1.ErrorCodeNotFound || got.Data.Reason != "no_such_container" ||
		got.Message != "no \x1b[2Jmain" || !printable(got) {
		t.Fatalf("%q", err)
	}
}

// replay is a connection whose other end has sent all that it ever will.
type replay struct {
	net.Conn

	from *bytes.Reader
	sent int
}

//nolint:wrapcheck // The caller compares io.EOF.
func (r *replay) Read(data []byte) (int, error) { return r.from.Read(data) }

func (r *replay) Close() error { return nil }

func (r *replay) Write(data []byte) (int, error) {
	r.sent += len(data)

	return len(data), nil
}

func answered(message string) *replay {
	var data bytes.Buffer

	_ = shared.WriteMessage(&data, []byte(message))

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
	large.Command.Args = []string{strings.Repeat("x", shared.MaxMessage)}

	for method, params := range map[string]any{
		"exec": large, "shutdown": nil, health: "\xff",
	} {
		conn := answered(okAnswer + `"result":{}}`)

		err := control.Call(t.Context(), conn, method, params, nil)
		if err == nil || conn.sent != 0 ||
			method == "exec" && !strings.HasPrefix(err.Error(), "the command is too large") {
			t.Errorf("%s: %v after %d bytes", method, err, conn.sent)
		}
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

			_, _ = shared.ReadMessage(peer)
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

// The end of ctx does nothing to the streams of a command that has started.
func TestCallContextAfterwards(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		tunnel := newTun()
		conn := connect(t, &fakeBackend{tunnel: tunnel}) //nolint:exhaustruct_v5 // fixture
		ctx, cancel := context.WithCancel(t.Context())

		var started guestv1.ExecResult

		err := control.Call(ctx, conn, "exec", execParams(), &started)
		if err != nil || !started.Started {
			t.Fatal(started, err)
		}

		cancel()
		synctest.Wait()

		err = shared.WriteFrame(conn, shared.Frame{Channel: shared.Input, Payload: []byte("hi")})
		if err != nil {
			t.Fatal(err)
		}

		if frame := <-tunnel.in; string(frame.Payload) != "hi" {
			t.Error(frame)
		}
	})
}

func TestCallContext(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		client, server := net.Pipe()

		go func() { _, _ = shared.ReadMessage(server) }() // and never answer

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
