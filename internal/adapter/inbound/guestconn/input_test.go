// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn_test

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io"
	"math/rand/v2"
	"net/http"
	"strconv"
	"sync"
	"testing"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

// task is one command: the host's end, and the guest's two streams.
type task struct {
	exec *guestconn.Exec
	out  *io.PipeWriter // the guest's output stream
	in   io.ReadCloser  // the guest's input stream
}

func openTask(t *testing.T, ctrl *guestconn.Control, client *http.ClientConn, name string) task {
	t.Helper()

	exec := ctrl.OpenExec(name)
	body, out := io.Pipe()
	output := postExec(t, client, "/v1/execs/"+name, exec.Tunnel.Id, body)
	input := postExec(t, client, "/v1/execs/"+name, exec.Tunnel.InputId, http.NoBody)

	t.Cleanup(func() {
		_ = errors.Join(exec.Close(), out.Close(), output.Body.Close(), input.Body.Close())
	})

	return task{exec, out, input.Body}
}

func random(size int) []byte {
	data := make([]byte, size)
	_, _ = rand.NewChaCha8(sha256.Sum256([]byte(strconv.Itoa(size)))).Read(data)

	return data
}

// receive reads the guest's input until it ends. The sum covers the input, and
// ended reports whether the host said that it ended.
func receive(in io.Reader) ([sha256.Size]byte, bool) {
	hash := sha256.New()

	for {
		frame, err := shared.ReadInput(in)
		if err != nil || frame.Channel == shared.EndOfInput {
			return [sha256.Size]byte(hash.Sum(nil)), err == nil
		}

		hash.Write(frame.Payload)
	}
}

func exit(out *io.PipeWriter) {
	_, _ = out.Write(stFrame(`{"type":"exit","code":0}`))
	_ = out.Close()
}

// Both directions of one command at once, which locks up on a single stream
// (golang/go#82615).
//
//nolint:paralleltest // bubble runs the test in parallel
func TestExecBothDirections(t *testing.T) { bubble(execBothDirections)(t) }

//nolint:thelper // the body of the test above
func execBothDirections(t *testing.T) {
	machine := commanded(t)
	ctrl, client := machine.control, machine.client
	cmd := openTask(t, ctrl, client, "full")
	input, output := random(8<<20), random(8<<20+1)

	var host, guest sync.WaitGroup

	host.Go(func() {
		n, err := cmd.exec.Write(input)
		err = errors.Join(err, cmd.exec.CloseWrite())

		if n != len(input) || err != nil {
			t.Error("input:", n, err)
		}
	})
	guest.Go(func() {
		if sum, ended := receive(cmd.in); !ended || sum != sha256.Sum256(input) {
			t.Error("the guest's input differs, ended:", ended)
		}
	})
	guest.Go(func() {
		for rest := output; len(rest) > 0; {
			chunk := rest[:min(len(rest), shared.MaxPayload)]
			_ = shared.WriteFrame(cmd.out, shared.Frame{Channel: shared.Output, Payload: chunk})
			rest = rest[len(chunk):]
		}
	})

	host.Go(func() {
		guest.Wait()
		exit(cmd.out)
	})

	sum, _, err := drainExec(cmd.exec)
	if want := sha256.Sum256(output); !errors.Is(err, io.EOF) || !bytes.Equal(sum, want[:]) {
		t.Error("the host's output differs:", err)
	}

	host.Wait()
}

//nolint:paralleltest // bubble runs the test in parallel
func TestExecSlowReader(t *testing.T) { bubble(execSlowReader)(t) }

//nolint:thelper // the body of the test above
func execSlowReader(t *testing.T) {
	machine := commanded(t)
	ctrl, client := machine.control, machine.client
	cmd := openTask(t, ctrl, client, "slow")
	input, start := random(2<<20), time.Now()
	done := make(chan struct{})

	go func() {
		defer close(done)

		time.Sleep(5 * time.Second)

		if sum, ended := receive(cmd.in); !ended || sum != sha256.Sum256(input) {
			t.Error("the guest's input differs, ended:", ended)
		}
	}()

	_, err := cmd.exec.Write(input)
	if err != nil || time.Since(start) < 5*time.Second {
		t.Error("Write didn't wait for the reader:", time.Since(start), err)
	}

	err = cmd.exec.CloseWrite()
	if err != nil {
		t.Error(err)
	}

	<-done
}

//nolint:paralleltest // bubble runs the test in parallel
func TestExecInputFrames(t *testing.T) { bubble(execInputFrames)(t) }

//nolint:thelper // the body of the test above
func execInputFrames(t *testing.T) {
	machine := commanded(t)
	ctrl, client := machine.control, machine.client
	cmd := openTask(t, ctrl, client, "tty")

	err := cmd.exec.Resize(guestv1.TtySize{Width: 120, Height: 40})
	_, werr := cmd.exec.Write([]byte("hi"))

	err = errors.Join(err, werr, cmd.exec.CloseWrite())
	if err != nil {
		t.Fatal(err)
	}

	_, werr = cmd.exec.Write([]byte("late"))
	if !errors.Is(werr, guestconn.ErrInputClosed) ||
		!errors.Is(cmd.exec.CloseWrite(), guestconn.ErrInputClosed) {
		t.Error("input after its end:", werr)
	}

	_ = cmd.exec.Close() // what was sent before still arrives

	for _, want := range []string{`4{"height":40,"width":120}`, "0hi", "255\x00"} {
		frame, err := shared.ReadInput(cmd.in)
		if got := strconv.Itoa(int(frame.Channel)) + string(frame.Payload); got != want {
			t.Errorf("got %q, want %q: %v", got, want, err)
		}
	}
}

//nolint:paralleltest // bubble runs the test in parallel
func TestExecInputAfterExit(t *testing.T) { bubble(execInputAfterExit)(t) }

//nolint:thelper // the body of the test above
func execInputAfterExit(t *testing.T) {
	machine := commanded(t)
	ctrl, client := machine.control, machine.client
	cmd := openTask(t, ctrl, client, "ended")
	blocked := make(chan error, 1)

	go func() {
		_, err := cmd.exec.Write(random(1 << 20)) // more than the guest takes
		blocked <- err
	}()

	time.Sleep(100 * time.Millisecond)

	go exit(cmd.out)

	_, _, err := drainExec(cmd.exec)
	_, werr := cmd.exec.Write([]byte("late"))

	for _, got := range []error{
		<-blocked, werr, cmd.exec.Resize(guestv1.TtySize{Width: 1, Height: 1}), cmd.exec.CloseWrite(),
	} {
		if !errors.Is(got, guestconn.ErrExited) {
			t.Error("want ErrExited:", got, err)
		}
	}

	if _, ended := receive(cmd.in); ended {
		t.Error("the end of a command looks like the end of its input")
	}
}

// A guest that doesn't end the output stream after exit gets it reset.
//
//nolint:paralleltest // bubble runs the test in parallel
func TestExecExitGrace(t *testing.T) { bubble(execExitGrace)(t) }

//nolint:thelper // the body of the test above
func execExitGrace(t *testing.T) {
	machine := commanded(t)
	ctrl, client := machine.control, machine.client
	cmd := openTask(t, ctrl, client, "grace")

	go func() { _, _ = cmd.out.Write(stFrame(`{"type":"exit","code":0}`)) }()

	_, first := cmd.exec.ReadFrame()
	start := time.Now()
	_, err := cmd.exec.ReadFrame()

	if waited := time.Since(start); first != nil || !errors.Is(err, guestconn.ErrLost) ||
		waited != time.Second {
		t.Error("after exit:", waited, first, err)
	}
}

//nolint:paralleltest // bubble runs the test in parallel
func TestExecLostInput(t *testing.T) { bubble(execLostInput)(t) }

//nolint:thelper // the body of the test above
func execLostInput(t *testing.T) {
	machine := commanded(t)
	ctrl, client := machine.control, machine.client
	dropped, cut := openTask(t, ctrl, client, "dropped"), openTask(t, ctrl, client, "cut")

	_ = dropped.in.Close() // the guest resets the input stream

	_, err := dropped.exec.Write(random(1 << 20))
	cerr := dropped.exec.CloseWrite()

	if !errors.Is(err, guestconn.ErrLost) || !errors.Is(cerr, guestconn.ErrLost) {
		t.Error("want ErrLost:", err, cerr)
	}

	time.AfterFunc(100*time.Millisecond, func() { _ = client.Close() })

	_, err = cut.exec.Write(random(1 << 20))
	if !errors.Is(err, guestconn.ErrSessionEnded) && !errors.Is(err, guestconn.ErrLost) {
		t.Error("after the session:", err)
	}
}

//nolint:paralleltest // bubble runs the test in parallel
func TestExecStuckInput(t *testing.T) { bubble(execStuckInput)(t) }

//nolint:thelper // the body of the test above
func execStuckInput(t *testing.T) {
	machine := commanded(t)
	ctrl, client := machine.control, machine.client
	stuck := openTask(t, ctrl, client, "stuck")
	blocked := make(chan error, 1)

	go func() {
		_, err := stuck.exec.Write(random(1 << 20))
		blocked <- err
	}()

	var group sync.WaitGroup

	for number := range 15 {
		group.Go(func() {
			cmd := openTask(t, ctrl, client, "c"+strconv.Itoa(number))
			input := random(256<<10 + number)

			go func() {
				_, _ = cmd.exec.Write(input)
				_ = cmd.exec.CloseWrite()
			}()

			if sum, ended := receive(cmd.in); !ended || sum != sha256.Sum256(input) {
				t.Error("input differs for command", number)
			}

			go exit(cmd.out)

			_, _, err := drainExec(cmd.exec)
			if !errors.Is(err, io.EOF) {
				t.Error(err)
			}
		})
	}

	group.Wait()

	select {
	case err := <-blocked:
		t.Fatal("the stuck command's Write returned:", err)
	default:
	}

	_ = stuck.exec.Close()

	err := <-blocked
	if _, ended := receive(stuck.in); ended || !errors.Is(err, guestconn.ErrExecClosed) {
		t.Error("after Close:", ended, err)
	}
}
