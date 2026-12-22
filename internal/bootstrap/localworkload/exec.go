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
	startPoll = 50 * time.Millisecond
	// startWait holds back the probe for a running command. A command that
	// ends sooner costs no probe, and each probe takes one of the guest's few
	// calls from commands that start at the same time.
	startWait = 100 * time.Millisecond

	// resume does nothing to a running command, and reaches it only once it runs.
	resume = workload.Signal("CONT")

	notStarted   = "no command was started in the workload"
	commandEnded = "the command in the workload ended"
	commandKill  = "killed the command in the workload"
	stillRunning = "the command may still be running in the workload"
	// The supervisor stops a command that nothing waits for.
	stoppedWaiting = "stopped waiting, so the workload stops its command"
	termGrace      = 10 * time.Second
)

// interruption reports a signal to the CLI. It counts as a canceled context,
// which gives the exit status of an interrupted command.
type interruption string

func (i interruption) Error() string { return string(i) }

func (interruption) Is(target error) bool { return target == context.Canceled }

type connector func(context.Context) (port.Guest, error)

// execute runs args in the guest that connect returns. A signal on signals goes
// to the command.
func execute(
	ctx context.Context,
	connect connector,
	args []string,
	stdin io.Reader,
	stdout, stderr io.Writer,
	signals <-chan os.Signal,
) (int, error) {
	guest, err := await(ctx, connect, signals)
	if err != nil {
		return 0, err
	}

	// Canceling ctx would only drop the stream and leave the command running.
	// The signal reaches the guest instead.
	running, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()

	var command workload.Command

	command.Args = args

	proc, err := guest.Start(running, command, stdout, stderr)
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
	go feed(proc, stdin, done, unreadable)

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

// wait sees a main process to its end. A first signal goes to it, and a second
// one stops waiting. TERM asks afakt to end, so a kill follows it in time.
func wait(proc port.Process, stdin io.Reader, signals <-chan os.Signal) (int, error) {
	var (
		exit workload.Exit
		err  error
	)

	done := make(chan struct{})

	go func() {
		defer close(done)

		exit, err = proc.Wait()
	}()

	unreadable := make(chan error, 1)
	// Without stdin, the supervisor has already ended the input.
	if stdin != nil {
		go feed(proc, stdin, done, unreadable)
	}

	for interrupted := false; ; interrupted = true {
		select {
		case <-done:
			return exit.Code, errors.Join(err)
		case sig := <-signals:
			if interrupted {
				return 0, interruption(stoppedWaiting)
			}

			// The send must not delay a second interrupt.
			go func() { _ = proc.Signal(guestSignal(sig)) }()

			if sig == syscall.SIGTERM {
				time.AfterFunc(termGrace, func() { _ = proc.Signal(workload.Kill) })
			}
		case inputErr := <-unreadable:
			// The command must not take a part of the input for all of it.
			killErr := proc.Signal(workload.Kill)

			return 0, errors.Join(fmt.Errorf("read standard input: %w", inputErr), killErr)
		}
	}
}

func guestSignal(sig os.Signal) workload.Signal {
	if sig == syscall.SIGTERM {
		return workload.Terminate
	}

	return workload.Interrupt
}

// await connects without ctx's cancellation, which would stop the workload
// itself if it arrived during a launch. An interrupt abandons the attempt.
//
//nolint:ireturn // It passes on the Guest port.
func await(ctx context.Context, connect connector, signals <-chan os.Signal) (port.Guest, error) {
	type result struct {
		guest port.Guest
		err   error
	}

	results := make(chan result, 1)

	go func() {
		guest, err := connect(context.WithoutCancel(ctx))
		results <- result{guest: guest, err: err}
	}()

	select {
	case found := <-results:
		if ctx.Err() == nil {
			return found.guest, found.err
		}
	case <-signals:
	case <-ctx.Done():
	}

	return nil, interruption(notStarted)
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
func feed(proc port.Process, source io.Reader, done <-chan struct{}, unreadable chan<- error) {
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

	// An older guest image loses an end of input that arrives before the command
	// starts, and the command then waits for it forever.
	for wait := startWait; ; wait = startPoll {
		select {
		case <-done:
			return
		case <-time.After(wait):
		}

		if proc.Signal(resume) == nil {
			break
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
