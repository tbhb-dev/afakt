// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hosttest_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"slices"
	"sync"
	"testing"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
	"go.tbhb.dev/afakt/internal/guest/tasklog"
)

// unread is more input or output than the streams take without a reader.
const unread = 256 << 10

// program is a command that gets its input through a pipe, as from containerd.
type program struct {
	*io.PipeWriter

	input  *io.PipeReader
	exited chan struct{}
	task   *hostconn.Task

	exec *guestconn.Exec // the newest tunnel
	done <-chan error    // the guest's result
	sent chan error      // the result of send
}

//nolint:wrapcheck // test
func (p *program) CloseWrite() error { return p.Close() }

func (*program) Resize(context.Context, uint32, uint32) error { return nil }

func (p *program) ExitCode(ctx context.Context) (*int, error) {
	select {
	case <-p.exited:
	case <-ctx.Done():
	}

	return new(int), ctx.Err()
}

func start(t *testing.T, guest *hostconn.Session, host *guestconn.Control, name string) *program {
	t.Helper()

	reader, writer := io.Pipe()
	//nolint:exhaustruct_v5 // no tunnel yet
	prog := &program{
		PipeWriter: writer, input: reader, exited: make(chan struct{}), sent: make(chan error, 1),
	}
	prog.task = &hostconn.Task{Process: prog, Log: createLog(t, name)}
	prog.exec, prog.done = openTask(t, guest, host, name, nil, prog.task)

	return prog
}

// send writes all of the input and its end.
func (p *program) send(input []byte) {
	_, err := p.exec.Write(input)
	p.sent <- errors.Join(err, p.exec.CloseWrite())
}

// exit ends the command, which then takes no more input.
func (p *program) exit() {
	_ = p.input.CloseWithError(io.ErrClosedPipe)

	close(p.exited)
	p.task.Log.Close()
}

// echo is cat: it sends the input back, and exits at its end.
func (p *program) echo(t *testing.T, input []byte) {
	t.Helper()

	go func() {
		_, _ = io.Copy(p.task.Log.Writer(tasklog.Stdout), p.input)
		p.exit()
	}()

	checkExec(t, p.exec, p.done, input, nil, 0, new(int))

	err := <-p.sent
	if err != nil {
		t.Error(err)
	}
}

func random(size int) []byte {
	data := make([]byte, size)
	_, _ = rand.NewChaCha8([32]byte{}).Read(data)

	return data
}

//nolint:paralleltest // so much data beside the other tests' streams would slow those down
func TestInputEcho(t *testing.T) {
	session, control := execSession(t)
	prog, input := start(t, session, control, "echo"), random(64<<20)

	go prog.send(input)

	prog.echo(t, input)
}

// Fifteen commands run to their end beside one that doesn't read its input.
// When that one reads at last, nothing is lost.
func TestInputUnread(t *testing.T) {
	t.Parallel()

	session, control := execSession(t)
	late, input := start(t, session, control, "late"), random(unread)

	go late.send(input)

	var others sync.WaitGroup
	for i := range 15 {
		others.Go(func() {
			prog := start(t, session, control, fmt.Sprintf("task-%d", i))

			go prog.send(input)

			prog.echo(t, input)
		})
	}

	others.Wait()

	if len(late.sent) != 0 {
		t.Fatal("the write didn't wait for the command:", <-late.sent)
	}

	late.echo(t, input)
}

// The first tunnel is cut, or lost with its session, or still open when the
// second one comes. The process hasn't read anything until then.
func TestInputAttach(t *testing.T) {
	t.Parallel()

	for _, end := range []string{"cut", "lost", "open"} {
		checkAttach(t, end)
	}
}

func checkAttach(t *testing.T, end string) {
	t.Helper()

	session, control := execSession(t)
	prog, input := start(t, session, control, end), random(unread)
	first, before := prog.exec, 20_000
	least := before

	// The guest has all but the first of these frames waiting.
	for part := range slices.Chunk(input[:before], 100) {
		_, _ = first.Write(part)
	}

	switch end {
	case "cut":
		_ = first.Close()
	case "lost": // and with it what the guest hasn't read from the connection
		_ = session.Close()
		session, control = execSession(t)
		least = 0
	}

	prog.exec, prog.done = openTask(t, session, control, end, nil, prog.task)

	go prog.send(input[before:])

	got, err := io.ReadAll(prog.input)
	kept := len(got) - len(input[before:])

	if err != nil || kept < least ||
		!bytes.Equal(got, slices.Concat(input[:kept], input[before:])) {
		t.Fatalf("%s: %d bytes, %d from the first tunnel: %v", end, len(got), kept, err)
	}

	for err == nil { // The host learns that the first tunnel is over.
		_, err = first.Write([]byte("late"))
	}

	prog.echo(t, nil) // The input has ended.
}

// The guest ends the input stream of an ended command, whether the host is
// writing to it or not, and although the host doesn't read the output.
func TestInputAfterExit(t *testing.T) {
	t.Parallel()

	session, control := execSession(t)
	writing, data := start(t, session, control, "writing"), random(unread)
	idle := start(t, session, control, "idle")

	writeLog(t, writing.task.Log, tasklog.Stdout, data)
	writeLog(t, idle.task.Log, tasklog.Stdout, data)

	go writing.send(data)

	_, _ = writing.input.Read(make([]byte, 1)) // The rest of the write waits.
	began := time.Now()

	writing.exit()

	err := <-writing.sent
	if waited := time.Since(began); waited > time.Second || err == nil {
		t.Errorf("the write ended after %v: %v", waited, err)
	}

	idle.exit()

	for err = nil; err == nil; time.Sleep(time.Millisecond) { // The guest ends the input.
		err = idle.exec.Resize(guestv1.TtySize{Width: 1, Height: 1})
	}

	_ = idle.exec.Close() // Nothing else ends the unread output.

	if <-idle.done == nil { // Both streams have ended.
		t.Error("the unread output arrived")
	}
}
