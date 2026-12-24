// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

func tcpExec(t *testing.T) (*guestconn.Control, *http.ClientConn, chan error) {
	t.Helper()

	host, guest, _ := shared.New()
	//nolint:exhaustruct_v5 // ephemeral loopback port
	tcp, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil || tcp == nil {
		panic(err)
	}

	ended, ready := make(chan error, 8), make(chan *guestconn.Control, 1)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)

	go func() {
		//nolint:exhaustruct_v5 // unused
		done <- guestconn.Serve(ctx, tcp, host, guestconn.Config{
			Ready: func(c *guestconn.Control) { ready <- c }, Ended: func(e error) { ended <- e },
		})
	}()

	raw, err := new(net.Dialer).DialContext(t.Context(), "tcp4", tcp.Addr().String())
	if err != nil || raw == nil {
		panic(err)
	}

	sec, err := guest.Connect(t.Context(), raw)
	if err != nil || sec == nil {
		t.Fatal("the guest's handshake:", err)
	}

	//nolint:exhaustruct_v5 // fields that matter
	transport := &http.Transport{
		Protocols: h2c(),
		//nolint:exhaustruct_v5 // client stream window
		HTTP2:       &http.HTTP2Config{MaxReceiveBufferPerStream: 64 << 10},
		DialContext: func(context.Context, string, string) (net.Conn, error) { return sec, nil },
	}
	client, _ := transport.NewClientConn(t.Context(), "http", "host:80")
	pipeR, pipeW := io.Pipe()

	hello(t, client, `{"session_seq":1}`)
	resp := postExec(t, client, "/v1/control", "", pipeR)

	t.Cleanup(func() {
		_ = errors.Join(pipeW.Close(), resp.Body.Close(), client.Close(), tcp.Close())

		cancel()

		err := <-done
		if err != nil {
			t.Error(err)
		}
	})

	return <-ready, client, ended
}

func postExec(
	t *testing.T, client *http.ClientConn, path, tunnelID string, body io.Reader,
) *http.Response {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://host"+path, body)
	if err != nil || req == nil {
		panic(err)
	}

	if tunnelID != "" {
		req.Header.Set("Afakt-Tunnel", tunnelID)
	}

	resp, err := client.RoundTrip(req)
	if err != nil || resp == nil {
		return &http.Response{Body: http.NoBody} //nolint:exhaustruct_v5 // session ended
	}

	return resp
}

func stFrame(body string) []byte {
	hdr := append([]byte{byte(shared.Status), 0, 0}, body...)
	binary.BigEndian.PutUint16(hdr[1:], uint16(len(body))) //nolint:gosec // test payload

	return hdr
}

func runExec(
	t *testing.T, ctrl *guestconn.Control, client *http.ClientConn,
	task string, data, prefix []byte, exit bool, delay time.Duration,
) {
	t.Helper()

	exec := ctrl.OpenExec(task)
	pipeR, pipeW := io.Pipe()
	resp := postExec(t, client, "/v1/execs/"+task, exec.Tunnel.Id, pipeR)

	defer func() { _, _ = resp.Body.Close(), exec.Close() }()

	done := make(chan struct{})

	go func() {
		defer func() { _ = pipeW.Close(); close(done) }()

		_, _ = pipeW.Write(prefix)

		for rest := data; len(rest) > 0; {
			chunk := rest[:min(len(rest), shared.MaxPayload)]
			_ = shared.WriteFrame(pipeW, shared.Frame{Channel: shared.Output, Payload: chunk})
			rest = rest[len(chunk):]
		}

		if exit {
			_, _ = pipeW.Write(stFrame(`{"type":"exit","code":0}`))
		}
	}()

	time.Sleep(delay)

	got, meta, rerr := drainExec(exec)

	<-done

	want := sha256.Sum256(data)
	if (!exit && errors.Is(rerr, io.EOF)) ||
		(exit && (!errors.Is(rerr, io.EOF) || !bytes.Equal(got, want[:]) ||
			(len(prefix) > 0 && meta != "truncatedeexit"))) {
		t.Errorf("%s: err=%v meta=%q", task, rerr, meta)
	}
}

func drainExec(exec *guestconn.Exec) ([]byte, string, error) {
	hash, meta := sha256.New(), ""

	for {
		frame, err := exec.ReadFrame()
		if err != nil {
			return hash.Sum(nil), meta, err
		}

		switch frame.Channel {
		case shared.Output:
			hash.Write(frame.Data)
		case shared.ErrorOutput:
			meta += string(frame.Data)
		case shared.Status:
			meta += string(frame.Status.Type)
		case shared.Input, shared.WindowSize, shared.EndOfInput:
			meta += "?"
		}
	}
}

func TestExecOutput(t *testing.T) {
	t.Parallel()

	ctrl, client, _ := tcpExec(t)
	bulk := bytes.Repeat([]byte("abcdefgh"), 10<<17) // 10 MiB

	extra := append(stFrame(`{"type":"truncated","missed_bytes":4}`),
		byte(shared.ErrorOutput), 0, 1, 'e')

	runExec(t, ctrl, client, "late", bulk, extra, true, 100*time.Millisecond)
	runExec(t, ctrl, client, "miss", bulk[:1<<20], nil, false, 0)

	stuck := ctrl.OpenExec("t0")
	pipeR, pipeW := io.Pipe()
	resp := postExec(t, client, "/v1/execs/t0", stuck.Tunnel.Id, pipeR)

	go func() {
		for range 4 {
			_ = shared.WriteFrame(pipeW, shared.Frame{
				Channel: shared.Output, Payload: bulk[:shared.MaxPayload],
			})
		}
	}()

	var group sync.WaitGroup

	for i := range 15 {
		//nolint:gosec // 0..14
		group.Go(func() { runExec(t, ctrl, client, string(rune('a'+i)), bulk[:64], nil, true, 0) })
	}

	group.Wait()

	_ = errors.Join(pipeW.Close(), resp.Body.Close(), stuck.Close())

	for i := range 100 {
		task := "s" + string(rune('0'+i/10)) + string(rune('0'+i%10))
		runExec(t, ctrl, client, task, bulk[:64], nil, true, 0)
	}
}

func TestExecErrors(t *testing.T) {
	t.Parallel()

	ctrl, client, ended := tcpExec(t)
	good, closed := ctrl.OpenExec("ok"), ctrl.OpenExec("gone")
	_ = closed.Close()

	check := func(path, tunnelID string, want int) {
		t.Helper()

		resp := postExec(t, client, path, tunnelID, http.NoBody)
		_ = resp.Body.Close()

		if resp.StatusCode != want {
			t.Fatalf("%s: %d want %d", path, resp.StatusCode, want)
		}
	}

	check("/v1/execs/other", good.Tunnel.Id, http.StatusBadRequest)
	check("/v1/execs/ok", good.Tunnel.Id, http.StatusOK)
	check("/v1/execs/ok", good.Tunnel.Id, http.StatusConflict)
	check("/v1/execs/gone", closed.Tunnel.Id, http.StatusNotFound)
	check("/v1/execs/gone", closed.Tunnel.InputId, http.StatusNotFound)

	// A stream that breaks off inside a frame ends its own command alone.
	broken := ctrl.OpenExec("broken")
	resp := postExec(t, client, "/v1/execs/broken", broken.Tunnel.Id,
		bytes.NewReader([]byte{byte(shared.Output), 0, 5, 'x'}))

	_, err := broken.ReadFrame()
	if err == nil || errors.Is(err, guestconn.ErrViolation) {
		t.Fatalf("broken frame: %v", err)
	}

	_ = resp.Body.Close()

	check("/v1/execs/x", "t_00000000000000000000000000", 0)

	if !errors.Is(<-ended, guestconn.ErrStream) {
		t.Fatal("want ErrStream")
	}
}

func TestExecViolations(t *testing.T) {
	t.Parallel()

	for name, body := range map[string][]byte{
		"bad status":      stFrame(`{"type":"truncated","missed_bytes":1,"code":0}`),
		"data after exit": append(stFrame(`{"type":"exit","code":0}`), 'x'),
		"host's channel":  {byte(shared.Input), 0, 1, 'x'},
		"no payload":      {byte(shared.Output), 0, 0},
		"long payload":    {byte(shared.Output), 0xff, 0xff},
	} {
		vCtrl, vClient, vEnded := tcpExec(t)
		exec := vCtrl.OpenExec("v")
		// Closing the answer early would reset the stream before all of body is sent.
		resp := postExec(t, vClient, "/v1/execs/v", exec.Tunnel.Id, bytes.NewReader(body))

		if name == "data after exit" {
			_, _ = exec.ReadFrame()
		}

		if !errors.Is(<-vEnded, guestconn.ErrViolation) {
			t.Fatalf("%s: want ErrViolation", name)
		}

		_, err := exec.ReadFrame()
		if err == nil || errors.Is(err, io.EOF) {
			t.Fatalf("%s: reader got %v", name, err)
		}

		_ = resp.Body.Close()
	}
}

// The guest answers the call, and then opens none of the command's streams, or
// only the one for its output.
func TestExecNotOpened(t *testing.T) {
	t.Parallel()

	for _, opened := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) { checkNotOpened(t, opened) })
	}
}

func checkNotOpened(t *testing.T, opened bool) {
	t.Helper()

	machine := commanded(t)
	exec := machine.control.OpenExec("a")
	//nolint:exhaustruct_v5 // fixture
	done := machine.call(t.Context(), "exec", guestv1.ExecParams{
		Id: "a", Tunnel: &exec.Tunnel, Command: guestv1.Command{Args: []string{"a"}},
	})
	machine.send(t, machine.receive(t),
		`{"jsonrpc":"2.0","id":"ID","result":{"exec_id":"a","started":true}}`)

	err := <-done
	if err != nil {
		t.Fatal(err)
	}

	began, read, written := time.Now(), make(chan error, 1), make(chan error, 1)

	go func() { _, err := exec.ReadFrame(); read <- err }()
	go func() { _, err := exec.Write([]byte("a")); written <- err }()

	if opened {
		body, out := io.Pipe()
		resp := postExec(t, machine.client, "/v1/execs/a", exec.Tunnel.Id, body)

		defer func() { _, _ = out.Close(), resp.Body.Close() }()
	}

	err = <-written
	if !errors.Is(err, guestconn.ErrNotOpened) || time.Since(began) != time.Minute {
		t.Errorf("input after %v: %v", time.Since(began), err)
	}

	synctest.Wait()

	if opened != (len(read) == 0) {
		t.Error("only a command without its output stream ends")
	}

	late := postExec(t, machine.client, "/v1/execs/a", exec.Tunnel.InputId, http.NoBody)
	_ = errors.Join(late.Body.Close(), exec.Close())

	err = <-read
	if late.StatusCode != http.StatusNotFound ||
		errors.Is(err, guestconn.ErrNotOpened) == opened {
		t.Errorf("late stream: %d, output: %v", late.StatusCode, err)
	}
}

// A command that has ended stays that way when its guest goes away, however many
// frames its reader has read.
func TestExecEndsBeforeSession(t *testing.T) {
	t.Parallel()

	for try := range 60 { // an error that comes first by chance shows up
		synctest.Test(t, func(t *testing.T) { checkEnded(t, try%3) })
	}
}

func checkEnded(t *testing.T, read int) {
	t.Helper()

	machine := commanded(t)
	cmd := openTask(t, machine.control, machine.client, "a")

	go func() {
		_, _ = cmd.out.Write([]byte{byte(shared.ErrorOutput), 0, 1, 'a'})
		exit(cmd.out)
	}()

	for range read {
		_, _ = cmd.exec.ReadFrame()
	}

	synctest.Wait()

	_ = machine.client.Close()

	_, got, err := drainExec(cmd.exec)
	_, never := machine.control.OpenExec("b").ReadFrame() // the guest can't open it

	if got != []string{"aexit", "exit", ""}[read] || !errors.Is(err, io.EOF) ||
		!errors.Is(never, guestconn.ErrSessionEnded) {
		t.Errorf("after %d frames: %q, %v, %v", read, got, err, never)
	}
}

// Close ends a Write that waits for a guest that reads nothing at all.
func TestExecCloseUnreadInput(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := commanded(t)
		cmd := openTask(t, machine.control, machine.client, "a")
		gate, written := make(chan struct{}), make(chan error, 1)

		synctest.Wait()
		machine.gate.Store(&gate)

		defer close(gate)

		go func() {
			_, err := cmd.exec.Write(random(1 << 20))
			written <- err
		}()

		synctest.Wait()

		_ = cmd.exec.Close()

		synctest.Wait()

		if len(written) == 0 {
			t.Fatal("Write still waits for the guest")
		}

		if err := <-written; !errors.Is(err, guestconn.ErrExecClosed) {
			t.Error(err)
		}
	})
}
