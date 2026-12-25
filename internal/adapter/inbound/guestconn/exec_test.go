// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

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

	// Without an exit status, the end of the stream is an error after all output.
	end := io.EOF
	if !exit {
		end = guestconn.ErrOutputLost
	}

	want := sha256.Sum256(data)
	if !errors.Is(rerr, end) || !exit && errors.Is(rerr, io.EOF) || !bytes.Equal(got, want[:]) ||
		(len(prefix) > 0 && meta != "truncatedeexit") {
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
	machine := commanded(t)
	ctrl, client := machine.control, machine.client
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

// A stream that the guest may not open gets 404, and the session goes on.
//
//nolint:paralleltest // bubble runs the test in parallel
func TestExecErrors(t *testing.T) { bubble(execErrors)(t) }

//nolint:thelper // the body of the test above
func execErrors(t *testing.T) {
	machine := commanded(t)
	ctrl, client := machine.control, machine.client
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

	check("/v1/execs/other", good.Tunnel.Id, http.StatusNotFound)
	check("/v1/execs/ok", good.Tunnel.Id, http.StatusOK)
	check("/v1/execs/ok", good.Tunnel.Id, http.StatusNotFound)
	check("/v1/execs/gone", closed.Tunnel.Id, http.StatusNotFound)
	check("/v1/execs/gone", closed.Tunnel.InputId, http.StatusNotFound)
	check("/v1/execs/x", "t_00000000000000000000000000", http.StatusNotFound)
	check("/v1/execs/x", "", http.StatusNotFound)
	check("/v1/execs/ok", good.Tunnel.InputId, http.StatusOK)

	// A stream that breaks off inside a frame ends its own command alone.
	broken := ctrl.OpenExec("broken")
	resp := postExec(t, client, "/v1/execs/broken", broken.Tunnel.Id,
		bytes.NewReader([]byte{byte(shared.Output), 0, 5, 'x'}))

	_, err := broken.ReadFrame()
	if err == nil || errors.Is(err, guestconn.ErrViolation) {
		t.Fatalf("broken frame: %v", err)
	}

	_ = resp.Body.Close()

	runExec(t, ctrl, client, "next", []byte("a"), nil, true, 0)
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
		machine := commanded(t)
		exec := machine.control.OpenExec("v")
		// Closing the answer early would reset the stream before all of body is sent.
		resp := postExec(t, machine.client, "/v1/execs/v", exec.Tunnel.Id, bytes.NewReader(body))

		if name == "data after exit" {
			_, _ = exec.ReadFrame()
		}

		if !errors.Is(<-machine.ended, guestconn.ErrViolation) {
			t.Fatalf("%s: want ErrViolation", name)
		}

		_, err := exec.ReadFrame()
		if err == nil || errors.Is(err, io.EOF) {
			t.Fatalf("%s: reader got %v", name, err)
		}

		_ = resp.Body.Close()
	}
}

const executed = `{"jsonrpc":"2.0","id":"ID","result":{"exec_id":"a","started":true}}`

// exec opens a command, and calls exec for it in the background.
func (g *guest) exec(t *testing.T) (*guestconn.Exec, chan error) {
	t.Helper()

	exec := g.control.OpenExec("a")

	return exec, g.call(t.Context(), "exec", guestv1.ExecParams{ //nolint:exhaustruct_v5 // fixture
		Id: "a", Tunnel: &exec.Tunnel,
		Command: guestv1.Command{Args: []string{"a"}}, //nolint:exhaustruct_v5 // no Env or Dir
	})
}

// The guest never opens one or both of a command's streams. Each has a time limit
// of its own, from the answer on.
func TestExecNotOpened(t *testing.T) {
	t.Parallel()

	for name, opened := range map[string]struct{ output, input bool }{
		"none": {false, false}, "output": {true, false}, "input": {false, true},
	} {
		for _, early := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s before the answer %t", name, early), func(t *testing.T) {
				t.Parallel()

				synctest.Test(t, func(t *testing.T) {
					checkNotOpened(t, opened.output, opened.input, early)
				})
			})
		}
	}
}

// partly answers a command, and opens the streams that the test asks for. That
// comes before the answer if it's early.
func (g *guest) partly(t *testing.T, output, input, early bool) *guestconn.Exec {
	t.Helper()

	exec, done := g.exec(t)
	callID := g.receive(t)
	answer := func() {
		g.send(t, callID, executed)

		err := <-done
		if err != nil {
			t.Fatal(err)
		}
	}

	if !early {
		answer()
	}

	if output {
		body, out := io.Pipe()
		resp := postExec(t, g.client, "/v1/execs/a", exec.Tunnel.Id, body)

		t.Cleanup(func() { _, _ = out.Close(), resp.Body.Close() })
	}

	if input {
		resp := postExec(t, g.client, "/v1/execs/a", exec.Tunnel.InputId, http.NoBody)

		t.Cleanup(func() { _ = resp.Body.Close() })
	}

	if early {
		time.Sleep(time.Hour) // the answer starts the limits
		answer()
	}

	return exec
}

func checkNotOpened(t *testing.T, output, input, early bool) {
	t.Helper()

	machine := commanded(t)
	exec := machine.partly(t, output, input, early)
	read, written := make(chan error, 1), make(chan error, 1)

	go func() { _, err := exec.ReadFrame(); read <- err }()
	go func() { _, err := exec.Write([]byte("a")); written <- err }()

	time.Sleep(time.Minute - time.Nanosecond)
	synctest.Wait()

	if len(read) != 0 || (len(written) != 0) != input {
		t.Error("a stream ended before its limit")
	}

	time.Sleep(time.Nanosecond)
	synctest.Wait()

	if (len(read) == 0) != output || len(written) == 0 {
		t.Fatal("only a command without its output stream ends")
	}

	_, err := exec.Write([]byte("a"))
	if !errors.Is(err, guestconn.ErrNotOpened) {
		t.Error("input:", err)
	}

	for _, id := range []string{exec.Tunnel.Id, exec.Tunnel.InputId} { // late, or again
		late := postExec(t, machine.client, "/v1/execs/a", id, http.NoBody)
		_ = late.Body.Close()

		if late.StatusCode != http.StatusNotFound {
			t.Error("late stream:", late.StatusCode)
		}
	}

	_ = exec.Close()

	err = <-read
	if errors.Is(err, guestconn.ErrNotOpened) == output || machine.reason() != nil {
		t.Error("output:", err)
	}
}

// The other calls that open a task's streams have the same limit as exec.
func TestTaskNotOpened(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := commanded(t)
		attached, held := machine.control.OpenExec("a"), machine.control.OpenExec("a")
		attach := guestv1.AttachParams{
			UnderscoreMeta: nil, TaskId: "a", Tunnel: attached.Tunnel, TtySize: nil,
		}
		start := started
		start.Tunnel = &held.Tunnel

		for _, call := range []struct {
			exec           *guestconn.Exec
			method, result string
			params         any
		}{
			{attached, "attach", `{"next_offset":0,"exited":false}`, attach},
			{held, "container.start", `{"started":true}`, start},
		} {
			done := machine.call(t.Context(), call.method, call.params)
			answer := `{"jsonrpc":"2.0","id":"ID","result":` + call.result + `}`
			machine.send(t, machine.receive(t), answer)

			err := <-done

			time.Sleep(time.Minute)
			synctest.Wait()

			_ = call.exec.Close() // does nothing after the limit

			_, limit := call.exec.ReadFrame()
			if err != nil || !errors.Is(limit, guestconn.ErrNotOpened) {
				t.Errorf("%s: %v, then %v", call.method, err, limit)
			}
		}
	})
}

// A stream that comes at its limit is too late, although its timer hasn't fired.
func TestExecLateTimer(t *testing.T) {
	t.Parallel()

	for want, early := range map[int]time.Duration{
		http.StatusOK: time.Nanosecond, http.StatusNotFound: 0,
	} {
		synctest.Test(t, func(t *testing.T) {
			machine := commanded(t)
			exec := machine.partly(t, false, false, false)
			machine.control.DelayLimits(time.Hour)
			time.Sleep(time.Minute - early)

			for _, id := range []string{exec.Tunnel.InputId, exec.Tunnel.Id} {
				stream := postExec(t, machine.client, "/v1/execs/a", id, http.NoBody)
				_ = stream.Body.Close()

				if stream.StatusCode != want {
					t.Errorf("%v before the limit: %d, want %d", early, stream.StatusCode, want)
				}
			}

			_, err := exec.ReadFrame() // the late timer still ends the wait
			if errors.Is(err, guestconn.ErrNotOpened) != (want == http.StatusNotFound) {
				t.Error("output:", err)
			}
		})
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

		go func() {
			_, err := cmd.exec.Write(random(1 << 20))
			written <- err
		}()

		synctest.Wait()

		if len(written) != 0 {
			t.Error("Write didn't wait for the guest")
		}

		_ = cmd.exec.Close()

		synctest.Wait()

		if len(written) == 0 {
			t.Error("Write still waits for the guest")
		}

		close(gate)

		err := <-written
		if !errors.Is(err, guestconn.ErrExecClosed) {
			t.Error(err)
		}

		// The guest reads again, and sees no end of the input.
		if _, ended := receive(cmd.in); ended || machine.reason() != nil {
			t.Error("Close ended the command's input, or the session")
		}
	})
}
