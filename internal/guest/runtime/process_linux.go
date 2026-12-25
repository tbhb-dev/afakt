// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/pkg/cio"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/guest/tasklog"
)

// outputWait is how long the rest of a command's output is read after its first
// process has ended. What it left running can hold the output open.
const outputWait = time.Second

var (
	errNoInput = errors.New("the process takes no input")
	errLingers = errors.New("the process may still run")
)

// running is a started process with its streams, as a hostconn.Process. Its
// Resize is containerd's, which ends with its context.
type running struct {
	client.Process

	id       string              // empty for a process 1 without one
	tunnel   *guestv1.ExecTunnel // nil if nobody reads the output
	terminal bool
	cancel   context.CancelFunc // ends the start
	settled  chan struct{}      // closes once the start has ended and failed is set
	failed   error              // why the start failed
	deleting chan struct{}      // full while a forget runs
	signals  int                // on their way to the process. The workload's mu guards it
	exited   <-chan client.ExitStatus

	input  *io.PipeWriter  // nil without input
	log    *tasklog.Log    // nil if nobody reads the output
	output *tasklog.Reader // all of the log
	ended  chan struct{}   // closes once the process has ended and code is set
	code   *int            // nil if nobody knows it
}

// ExitCode returns once the process has ended, or with ctx's error.
func (r *running) ExitCode(ctx context.Context) (*int, error) {
	select {
	case <-r.ended:
		return r.code, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("wait for the process: %w", ctx.Err())
	}
}

// Write waits until the input is on its way to the process, or the process has
// ended.
func (r *running) Write(input []byte) (int, error) {
	if r.input == nil {
		return 0, errNoInput
	}

	return r.input.Write(input) //nolint:wrapcheck // It says that the pipe is closed.
}

// CloseWrite never waits: what copies the input tells containerd of its end.
func (r *running) CloseWrite() error {
	if r.input == nil || r.IO().Config().Terminal {
		return nil
	}

	return r.input.Close() //nolint:wrapcheck // It's always nil.
}

// settle waits for the end of the start, and returns why that failed, or ctx's
// error.
func (r *running) settle(ctx context.Context) error {
	select {
	case <-r.settled:
		return r.failed
	case <-ctx.Done():
		return fmt.Errorf("wait for the start: %w", ctx.Err())
	}
}

// takeInput gives a process that's about to start an input, for record.
// containerd is told of the input's end, also after ctx has ended.
func (r *running) takeInput(ctx context.Context) io.Reader {
	reader, writer := io.Pipe()
	r.input = writer

	return endInput{reader, func() {
		_ = r.CloseIO(context.WithoutCancel(ctx), client.WithStdinCloser)
	}}
}

// stopInput ends the input without telling containerd, because the process has
// ended. A Write that waits returns, although what the process left running can
// still hold the pipe behind this one.
func (r *running) stopInput() {
	if r.input != nil {
		_ = r.input.CloseWithError(os.ErrProcessDone)
	}
}

// record makes a log for a process that's about to start, attaches the reader,
// and has containerd put the output into the log. The pipes go to folder too.
// The input comes from takeInput, or is nil.
func (r *running) record(folder, taskID string, input io.Reader) (cio.Creator, error) {
	log, err := tasklog.Create(folder, taskID)
	if err != nil {
		return nil, fmt.Errorf("record the output: %w", err)
	}

	r.log = log

	r.output, err = log.Attach(0)
	if err != nil {
		r.discard()

		return nil, fmt.Errorf("read the output: %w", err)
	}

	return cio.NewCreator(
		cio.WithStreams(
			input,
			recorder{log.Writer(tasklog.Stdout), log}, recorder{log.Writer(tasklog.Stderr), log},
		),
		cio.WithFIFODir(folder),
		func(streams *cio.Streams) { streams.Terminal = r.terminal },
	), nil
}

// discard deletes the log and the pipes.
func (r *running) discard() {
	r.stopInput() // Without a start, nothing else ends its copy.

	if r.log != nil {
		_ = r.log.Remove()
	}

	if r.Process != nil {
		r.IO().Cancel()
		_ = r.IO().Close()
	}
}

// await waits for the end of the process, and ends its input.
func (r *running) await(exited <-chan client.ExitStatus) {
	status := <-exited
	if status.Error() == nil {
		r.code = new(int(status.ExitCode()))
	}

	r.stopInput()
	close(r.ended)
}

// drain waits for the rest of a command's output after await. What the command
// left running can hold the output open, so this ends after outputWait. Time in
// which the log waits for its reader doesn't count. Process 1 needs no drain,
// because its container ends with it.
func (r *running) drain() {
	drained := make(chan struct{})

	go func() { defer close(drained); r.IO().Wait() }()

	ticker := time.NewTicker(eventPoll)
	defer ticker.Stop()

	for left := outputWait; left > 0; {
		select {
		case <-drained:
			return
		case <-ticker.C:
		}

		if !r.log.Blocked() {
			left -= eventPoll
		}
	}
}

// recorder puts one stream of a process into its log.
type recorder struct {
	io.Writer

	log *tasklog.Log
}

// ReadFrom makes the whole copy for cio, whose Wait hides that a copy failed.
// The log then ends with the error. The rest of the output is dropped, so that
// the process doesn't wait forever, and can still give its exit code.
func (r recorder) ReadFrom(pipe io.Reader) (int64, error) {
	count, err := io.Copy(r.Writer, pipe)
	if err != nil {
		r.log.Fail(fmt.Errorf("copy the output: %w", err))

		_, _ = io.Copy(io.Discard, pipe)
	}

	return count, err //nolint:wrapcheck // cio drops it.
}
