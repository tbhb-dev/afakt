// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/pkg/cio"
	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/tasklog"
)

// outputWait is how long the rest of a command's output is read after its first
// process has ended. What it left running can hold the output open.
const outputWait = time.Second

var (
	errNoInput = errors.New("the process takes no input")
	errLingers = errors.New("the process may still run")
)

// The errortype analyzer needs this to know how unix.Errno is used.
var _ error = unix.Errno(0)

// running is a started process with its streams, as a workloads.GuestProcess. Its
// Resize is containerd's, which ends with its context.
type running struct {
	client.Process

	id       string                  // empty for a process 1 without one
	command  *workloads.GuestCommand // the request of an exec, and nil for process 1
	terminal bool
	deleted  bool               // containerd has forgotten it
	cancel   context.CancelFunc // ends the start
	settled  chan struct{}      // closes once the start has ended and failed is set
	failed   error              // why the start failed
	deleting chan struct{}      // full while a forget runs
	exited   <-chan client.ExitStatus
	// handle is a pidfd, so it never means a later process with the same number.
	// It's nil if the process never ran, or had ended before it could be opened.
	handle *os.File

	input *io.PipeWriter // nil without input
	log   *tasklog.Log   // nil if nobody reads the output
	ended chan struct{}  // closes once the process has ended and code is set
	code  *int           // nil if nobody knows it

	reading sync.Mutex // guards output and removed
	output  *tasklog.Reader
	removed bool // the log's files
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

	return r.input.Close()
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

// open opens the handle of a process that has started.
func (r *running) open() error {
	pid := r.Pid()
	if pid == 0 { // It never ran.
		return nil
	}

	handle, err := unix.PidfdOpen(int(pid), 0)
	if errors.Is(err, unix.ESRCH) { // It has ended already.
		return nil
	}

	if err != nil {
		return fmt.Errorf("open a handle of the process: %w", err)
	}

	r.handle = os.NewFile(uintptr(handle), "pidfd")

	return nil
}

// signal signals the process, or with PIDFD_SIGNAL_PROCESS_GROUP in flags its
// whole group. Once the process has ended, it does nothing: what that left
// running gets no signal.
func (r *running) signal(signal unix.Signal, flags int) error {
	if r.handle == nil {
		return nil
	}

	raw, err := r.handle.SyscallConn()
	if err != nil {
		return err //nolint:wrapcheck // Signal says what failed.
	}

	// During this, forget can't close the descriptor. It fails once forget has.
	_ = raw.Control(func(handle uintptr) { err = send(int(handle), signal, flags) })

	return err
}

// send sends a signal through a pidfd whose process hasn't ended.
func send(handle int, signal unix.Signal, flags int) error {
	//nolint:gosec // A descriptor fits in 32 bits.
	process := []unix.PollFd{{Fd: int32(handle), Events: unix.POLLIN, Revents: 0}}

	ended, err := unix.Poll(process, 0)
	for errors.Is(err, unix.EINTR) {
		ended, err = unix.Poll(process, 0)
	}

	if err == nil && ended == 0 {
		err = unix.PidfdSendSignal(handle, signal, nil, flags)
	}

	if errors.Is(err, unix.ESRCH) { // It has ended since then.
		return nil
	}

	return err //nolint:wrapcheck // Signal says what failed.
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

	// Attached before the process starts, so that the log drops nothing before the host reads.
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
	r.removeLog()
	r.closeStreams()
}

// release gives up what a task no longer needs once its process is gone: its pipes, and after a failed start its log.
func (r *running) release() {
	if r.failed != nil {
		r.discard()

		return
	}

	r.stopInput()
	r.closeStreams()
}

func (r *running) closeStreams() {
	if r.Process != nil {
		r.IO().Cancel()
		_ = r.IO().Close()
	}
}

// removeLog deletes the files of the log, once.
func (r *running) removeLog() {
	r.reading.Lock()
	defer r.reading.Unlock()

	if r.log != nil && !r.removed {
		_ = r.log.Remove()
		r.removed = true
	}
}

// attach reads the output from offset on. The first call gets the reader that was there from the start.
//
//nolint:ireturn // The interface of the guest's handlers.
func (r *running) attach(offset uint64) (workloads.GuestOutput, error) {
	r.reading.Lock()
	defer r.reading.Unlock()

	if r.log == nil || r.removed {
		return nil, refused(workloads.GuestNotFound, "no_output")
	}

	reader := r.output
	if reader == nil || offset != 0 {
		var err error

		reader, err = r.log.Attach(offset)
		if errors.Is(err, tasklog.ErrBeyondEnd) {
			return nil, refused(workloads.GuestInvalid, "bad_offset")
		}

		if err != nil {
			return nil, fmt.Errorf("read the output: %w", err)
		}

		if r.output != nil {
			r.output.Close()
		}
	}

	r.output = nil

	return &taskOutput{reader: reader, task: r, whole: atomic.Bool{}}, nil
}

// taskOutput is one reader of a task's output. Once the host has read all of it, the log goes.
type taskOutput struct {
	reader *tasklog.Reader
	task   *running
	whole  atomic.Bool
}

func (o *taskOutput) Missed() uint64 { return o.reader.Missed() }

// Read returns io.EOF, unwrapped, once all of the output has been read.
func (o *taskOutput) Read(ctx context.Context, data []byte) (workloads.GuestStream, int, error) {
	stream, count, err := o.reader.Read(ctx, data)
	if err == io.EOF { //nolint:errorlint // A wrapped one isn't the end of the log.
		o.whole.Store(true)
	}

	return workloads.GuestStream(stream), count, err
}

// Close detaches, and leaves the task alone.
func (o *taskOutput) Close() {
	o.reader.Close()

	if o.whole.Load() {
		o.task.removeLog()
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
