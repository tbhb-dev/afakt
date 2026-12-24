// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
	"net/http"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

// controlled opens a session with its control stream, in memory. It returns the
// host's end, the guest's connection, and the reasons why sessions ended.
func controlled(t *testing.T) (*guestconn.Control, *http.ClientConn, chan error) {
	t.Helper()

	machine := start(t)
	client := machine.session(t, "1")
	body, sender := io.Pipe()
	response := postExec(t, client, "/v1/control", "", body)

	t.Cleanup(func() { _ = errors.Join(sender.Close(), response.Body.Close()) })

	return <-machine.control, client, machine.ended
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

//nolint:paralleltest // bubble runs the test in parallel
func TestExecOutput(t *testing.T) { bubble(execOutput)(t) }

//nolint:thelper // the body of the test above
func execOutput(t *testing.T) {
	ctrl, client, _ := controlled(t)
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

//nolint:paralleltest // bubble runs the test in parallel
func TestExecErrors(t *testing.T) { bubble(execErrors)(t) }

//nolint:thelper // the body of the test above
func execErrors(t *testing.T) {
	ctrl, client, ended := controlled(t)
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

//nolint:paralleltest // bubble runs the test in parallel
func TestExecViolations(t *testing.T) { bubble(execViolations)(t) }

//nolint:thelper // the body of the test above
func execViolations(t *testing.T) {
	for name, body := range map[string][]byte{
		"bad status":      stFrame(`{"type":"truncated","missed_bytes":1,"code":0}`),
		"data after exit": append(stFrame(`{"type":"exit","code":0}`), 'x'),
		"host's channel":  {byte(shared.Input), 0, 1, 'x'},
		"no payload":      {byte(shared.Output), 0, 0},
		"long payload":    {byte(shared.Output), 0xff, 0xff},
	} {
		vCtrl, vClient, vEnded := controlled(t)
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
