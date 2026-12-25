// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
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

	notStarted   = "no command was started in the workload"
	maybeStarted = "stopped waiting: the command may have run in the workload"
	commandEnded = "the command in the workload ended"
	commandKill  = "killed the command in the workload"
	stillRunning = "the command may still be running in the workload"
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
	guest, err := await(ctx, signals, func() (port.Guest, error) {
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

	proc, err := begin(ctx, signals, cancel, func() (port.Process, error) {
		return guest.Start(running, command, stdout, stderr)
	})
	if err != nil {
		return 0, errors.Join(err)
	}

	var exit workload.Exit

	done := make(chan struct{})

	go func() {
		defer close(done)

		exit, err = proc.Wait()
	}()

	unreadable := make(chan error, 1)
	go feed(proc, stdin, unreadable)

	select {
	case <-done:
		return exit.Code, errors.Join(err)
	case sig := <-signals:
		return 0, interrupt(proc, sig, done, signals)
	case inputErr := <-unreadable:
		// The command must not take a part of the input for all of it.
		killErr := proc.Signal(workload.Kill)

		return 0, errors.Join(fmt.Errorf("read standard input: %w", inputErr), killErr)
	}
}

func guestSignal(sig os.Signal) workload.Signal {
	if sig == syscall.SIGTERM {
		return workload.Terminate
	}

	return workload.Interrupt
}

// begin returns the result of start. A signal or the end of ctx cancels the start,
// and begin then waits for it to clean up. If the command has started all the same,
// begin kills it. A second signal ends either wait.
//
//nolint:ireturn // Guest.Start returns the process port.
func begin(
	ctx context.Context, signals <-chan os.Signal, cancel func(),
	start func() (port.Process, error),
) (port.Process, error) {
	started, ended, signaled := async(start), ctx.Done(), false

	for canceled := false; ; canceled = true {
		select {
		case <-ended:
			ended = nil // The signal that ended ctx can follow, and it's still the first.
		case <-signals:
			if signaled {
				return nil, interruption(maybeStarted)
			}

			signaled = true
		case found := <-started:
			// The end of ctx can fail the start before it's seen here.
			if !canceled && (found.err == nil || ctx.Err() == nil) {
				return found.value, found.err
			}

			if found.err != nil {
				return nil, interruption(maybeStarted)
			}

			started = async(func() (port.Process, error) {
				return nil, errors.Join(context.Canceled, found.value.Signal(workload.Kill))
			})
		}

		cancel()
	}
}

// await returns the guest that call connects to. A signal or the end of ctx
// abandons the call, which can go on.
//
//nolint:ireturn // It passes on the result of call.
func await(
	ctx context.Context, signals <-chan os.Signal, call func() (port.Guest, error),
) (port.Guest, error) {
	select {
	case found := <-async(call):
		// The end of ctx can fail the call before it's seen here.
		if found.err == nil || ctx.Err() == nil {
			return found.value, found.err
		}
	case <-signals:
	case <-ctx.Done():
	}

	return nil, interruption(notStarted)
}

// result is what a call has returned.
type result[T any] struct {
	value T
	err   error
}

// async runs call beside the caller, which doesn't have to wait for the result.
func async[T any](call func() (T, error)) <-chan result[T] {
	results := make(chan result[T], 1)

	go func() {
		value, err := call()
		results <- result[T]{value: value, err: err}
	}()

	return results
}

// inputReader keeps a failure to read apart from a failure to write.
type inputReader struct {
	source io.Reader
	err    error
}

func (r *inputReader) Read(data []byte) (int, error) {
	count, err := r.source.Read(data)
	if err != nil && !errors.Is(err, io.EOF) {
		r.err = err
	}

	return count, err //nolint:wrapcheck // io.Copy compares io.EOF itself.
}

// feed copies source, if any, to a command and then closes its input. It can
// outlive the command while it waits for more input.
func feed(proc port.Process, source io.Reader, unreadable chan<- error) {
	dest := proc.Stdin()

	if source != nil {
		input := &inputReader{source: source, err: nil}

		// A write fails once the command has ended or closed its input. Its
		// status says how it went, so only a failure to read is reported.
		_, _ = io.Copy(dest, input)

		if input.err != nil {
			unreadable <- input.err

			return
		}
	}

	_ = dest.Close()
}

// interrupt passes sig to the command, and kills it if it doesn't end in time
// or a second signal arrives.
func interrupt(
	proc port.Process, sig os.Signal, done <-chan struct{}, signals <-chan os.Signal,
) error {
	// A failed signal is followed by the kill. The send must not delay a second
	// interrupt.
	go func() { _ = proc.Signal(guestSignal(sig)) }()

	wait := killGrace

	select {
	case <-done:
		return interruption(commandEnded)
	case <-signals:
		wait = 0 // Return as soon as the kill is sent.
	case <-time.After(interruptGrace):
	}

	// Signal bounds its own wait.
	err := proc.Signal(workload.Kill)

	select {
	case <-done:
		return interruption(commandKill)
	case <-signals:
	case <-time.After(wait):
		if wait > 0 {
			return interruption(stillRunning)
		}
	}

	if err != nil {
		return interruption(stillRunning)
	}

	return interruption(commandKill)
}
