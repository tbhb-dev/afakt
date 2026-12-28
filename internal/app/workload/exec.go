// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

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

	answerWait = time.Minute // How long exec and shell wait for a silent workload.

	// ErrInterrupted is the error of an interruption before any command started.
	ErrInterrupted = interruption(notStarted)
)

// Local reaches the workloads on this computer.
type Local interface {
	// Enter returns the guest of a live workload whose main process hasn't ended. It
	// gives a silent one until wait to answer. The end of ctx only ends that wait.
	Enter(ctx context.Context, workloadID string, wait time.Duration) (port.Guest, error)
	// Exited returns the status of the workload's main process, if that has ended.
	Exited(ctx context.Context, workloadID string) (int, bool, error)
}

// interruption reports a signal to the CLI. It counts as a canceled context,
// which gives the exit status of an interrupted command.
type interruption string

func (i interruption) Error() string { return string(i) }

func (interruption) Is(target error) bool { return target == context.Canceled }

// enter waits for the workload's guest until ctx ends, as it does at a signal. Enter
// may not look at ctx yet, such as while it reads a configured file that's a pipe.
//
//nolint:ireturn // It returns whatever guest the Local has.
func enter(ctx context.Context, local Local, workloadID string) (port.Guest, error) {
	select {
	case found := <-async(func() (port.Guest, error) {
		return local.Enter(ctx, workloadID, answerWait)
	}):
		if ctx.Err() == nil {
			return found.value, found.err
		}
	case <-ctx.Done():
	}

	return nil, ErrInterrupted
}

// Exec runs args in a live workload. A nil stdin gives the command an empty input.
// A signal on signals goes to the command, or ends the wait for its start.
func Exec(
	ctx context.Context,
	local Local,
	workloadID string,
	args []string,
	stdin io.Reader,
	stdout, stderr io.Writer,
	signals <-chan os.Signal,
) (int, error) {
	code, err := execute(ctx, local, workloadID, args, stdin, stdout, stderr, signals)
	if err != nil || code != killedStatus {
		return code, err
	}

	memory := fmt.Errorf(
		"%w; run 'afakt workload exec --local %s -- dmesg' to check",
		errMemory,
		workloadID,
	)

	return code, whyKilled(ctx, local, workloadID, memory)
}

func execute(
	ctx context.Context,
	local Local,
	workloadID string,
	args []string,
	stdin io.Reader,
	stdout, stderr io.Writer,
	signals <-chan os.Signal,
) (int, error) {
	guest, err := enter(ctx, local, workloadID)
	if err != nil {
		return 0, err
	}

	// Canceling ctx would only drop the stream and leave the command running.
	// The signal reaches the guest instead.
	running, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()

	var command workload.Command

	command.Args, command.Dir = args, workspaceDir

	proc, err := begin(ctx, signals, cancel, func() (port.Process, error) {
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
