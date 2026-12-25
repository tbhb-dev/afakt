// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sync/atomic"
	"syscall"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	// interruptGrace is how long a signaled command has to end before a kill.
	interruptGrace = 3 * time.Second
	// killGrace is how long a killed command has to report that it ended.
	killGrace = time.Second
	// endDelay is how long the end of the input waits for a signal. Ctrl-C also
	// ends the program before exec in a pipe, whose end can arrive first.
	endDelay = 100 * time.Millisecond

	notStarted   = "no command was started in the workload"
	maybeStarted = "stopped waiting: the command may have run in the workload"
	commandEnded = "the command in the workload ended"
	commandKill  = "killed the command in the workload"
	stillRunning = "the command may still be running in the workload"
	partInput    = ", and it got only a part of its input"
)

// interruption reports a signal to the CLI. It counts as a canceled context,
// which gives the exit status of an interrupted command.
type interruption string

func (i interruption) Error() string { return string(i) }

func (interruption) Is(target error) bool { return target == context.Canceled }

type connector func(context.Context) (port.Guest, error)

// execute runs args in the guest that connect returns. A signal on signals goes
// to the command, or ends the wait for its start.
func execute(
	ctx context.Context,
	connect connector,
	args []string,
	stdin io.Reader,
	stdout, stderr io.Writer,
	signals <-chan os.Signal,
) (int, error) {
	// Canceling a launch would stop the workload itself.
	guest, err := await(ctx, signals, notStarted, func() (port.Guest, error) {
		return connect(context.WithoutCancel(ctx))
	})
	if ctx.Err() != nil {
		return 0, interruption(notStarted)
	}

	if err != nil {
		return 0, err
	}

	// Canceling ctx would only drop the stream and leave the command running.
	// The signal reaches the guest instead.
	running, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()

	var command workload.Command

	command.Args = args

	proc, err := await(ctx, signals, maybeStarted, func() (port.Process, error) {
		return guest.Start(running, command, stdout, stderr)
	})
	if err != nil {
		return 0, errors.Join(err)
	}

	return follow(proc, passInput(stdin, proc.Stdin()), signals)
}

// follow waits for a command, and passes on a signal. Only its loop decides that
// the source's end reaches the command, so a signal comes either before or after it.
func follow(proc port.Process, input *inputReader, signals <-chan os.Signal) (int, error) {
	var (
		exit   workload.Exit
		err    error
		endDue <-chan time.Time
	)

	done := make(chan struct{})

	go func() {
		defer close(done)

		exit, err = proc.Wait()
	}()

	for {
		select {
		case <-done:
			if err != nil {
				err = fmt.Errorf("%w%s", err, input.missing())
			}

			return exit.Code, err
		case sig := <-signals:
			input.stopped.Store(true)

			return 0, interrupt(proc, sig, done, signals) + interruption(input.missing())
		case inputErr := <-input.ended:
			if inputErr != nil {
				// The command must not take a part of the input for all of it.
				killErr := proc.Signal(workload.Kill)

				return 0, errors.Join(
					fmt.Errorf("read standard input: %w%s", inputErr, input.missing()), killErr,
				)
			}

			endDue = time.After(endDelay)
		case <-endDue:
			// A signal that's here too counts first, and the loop takes it next.
			if len(signals) == 0 {
				input.end()
			}
		}
	}
}

func guestSignal(sig os.Signal) workload.Signal {
	if sig == syscall.SIGTERM {
		return workload.Terminate
	}

	return workload.Interrupt
}

// await returns the result of call. A signal or the end of ctx abandons the
// call, which can go on, and returns abandoned.
//
//nolint:ireturn // It passes on the result of call.
func await[T any](
	ctx context.Context, signals <-chan os.Signal, abandoned interruption, call func() (T, error),
) (T, error) {
	type result struct {
		value T
		err   error
	}

	results := make(chan result, 1)

	go func() {
		value, err := call()
		results <- result{value: value, err: err}
	}()

	select {
	case found := <-results:
		// The end of ctx can fail the call before it's seen here.
		if found.err == nil || ctx.Err() == nil {
			return found.value, found.err
		}
	case <-signals:
	case <-ctx.Done():
	}

	var none T

	return none, abandoned
}

// inputReader passes standard input on to a command, and keeps a failure to read
// apart from a failure to write.
type inputReader struct {
	source  io.Reader
	dest    io.WriteCloser
	err     error
	stopped atomic.Bool // Set after a signal: the command gets nothing more.
	ended   chan error  // Gets the end of source as nil, or a failure to read it.
	endSent bool        // Only for the caller of end.
}

// passInput starts to copy source to dest. Without a source, it ends the input.
func passInput(source io.Reader, dest io.WriteCloser) *inputReader {
	input := new(inputReader)
	input.source, input.dest, input.ended = source, dest, make(chan error, 1)

	if source == nil {
		input.end()
	} else {
		go input.copy()
	}

	return input
}

func (r *inputReader) Read(data []byte) (int, error) {
	count, err := r.source.Read(data)
	if r.stopped.Load() {
		return 0, context.Canceled
	}

	if err != nil && !errors.Is(err, io.EOF) {
		r.err = err
	}

	return count, err //nolint:wrapcheck // io.Copy compares io.EOF itself.
}

// copy can outlive the command while it waits for more input.
func (r *inputReader) copy() {
	_, err := io.Copy(r.dest, r)

	// A write fails once the command has ended or closed its input. Its status
	// says how it went, so only the end of source or a failure to read counts.
	if err == nil || r.err != nil {
		r.ended <- r.err
	}
}

// end closes the command's input. That can wait for a command that reads slowly,
// and must not hold up a signal.
func (r *inputReader) end() {
	r.endSent = true

	go func() { _ = r.dest.Close() }()
}

// missing is what an error adds if the command didn't get the end of its input.
func (r *inputReader) missing() string {
	if r.endSent {
		return ""
	}

	return partInput
}

// interrupt passes sig to the command, and kills it if it doesn't end in time
// or a second signal arrives.
func interrupt(
	proc port.Process, sig os.Signal, done <-chan struct{}, signals <-chan os.Signal,
) interruption {
	// A failed signal is followed by the kill. The send must not delay a second
	// interrupt.
	go func() { _ = proc.Signal(guestSignal(sig)) }()

	wait := killGrace

	select {
	case <-done:
		return commandEnded
	case <-signals:
		wait = 0 // Return as soon as the kill is sent.
	case <-time.After(interruptGrace):
	}

	// Signal bounds its own wait.
	err := proc.Signal(workload.Kill)

	select {
	case <-done:
		return commandKill
	case <-signals:
	case <-time.After(wait):
		if wait > 0 {
			return stillRunning
		}
	}

	if err != nil {
		return stillRunning
	}

	return commandKill
}
