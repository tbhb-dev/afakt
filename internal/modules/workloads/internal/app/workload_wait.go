// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync/atomic"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

const (
	// The supervisor stops a command that nothing waits for.
	stoppedWaiting = "stopped waiting, so the workload stops its command"
	termGrace      = 10 * time.Second
)

// keyboard is the standard input of a run with -t, which is a terminal.
type keyboard struct{ io.Reader }

// Attend starts the main process of a new workload and sees it to its end. Then it
// deletes the workload if opts ask for that. A first signal on signals goes to the
// process, and a second one ends the wait. With a terminal in opts.Streams, stdin is
// that one.
func Attend(
	ctx context.Context,
	attached Attached,
	terminal Terminal,
	workloadID string,
	opts workloads.LocalRun,
	stdin io.Reader,
	stdout, stderr io.Writer,
	signals <-chan workloads.Signal,
) (int, error) {
	code, killed, err := attend(ctx, attached, terminal, opts.Streams.Terminal != "",
		stdin, stdout, stderr, signals)

	if opts.Remove && finished(err) {
		err = errors.Join(err,
			DeletionAdvice(workloadID, attached.Remove(context.WithoutCancel(ctx))))
	}

	return runResult(code, err, killed)
}

func attend(
	ctx context.Context, proc Attached, terminal Terminal, interactive bool,
	stdin io.Reader, stdout, stderr io.Writer, signals <-chan workloads.Signal,
) (int, bool, error) {
	var size *workloads.TerminalSize

	if interactive {
		stdin, size = keyboard{stdin}, usableSize(ctx, terminal, stdin)
	}

	//nolint:contextcheck // The terminal lasts as long as wait, not as the command's context.
	return wait(proc, func() error {
		return proc.Follow(context.WithoutCancel(ctx), size, stdout, stderr)
	}, terminal, stdin, signals)
}

// runResult adds advice about the main process's exit status, unless the run failed.
func runResult(code int, err error, killed bool) (int, error) {
	switch {
	case err != nil:
		return 0, err
	case code == domain.KilledStatus && !killed:
		return code, errMemory
	default:
		return code, nil
	}
}

// finished says whether the wait left nothing running that needs a TERM. After
// another failure the command may still run, so the supervisor stops it, and
// deletes the workload, once afakt is gone.
func finished(err error) bool {
	return err == nil || errors.Is(err, context.Canceled) || errors.Is(err, workloads.ErrStopped)
}

// wait sees a main process to its end. A first signal goes to it, and a second
// one stops waiting. TERM asks afakt to end, so a kill follows it in termGrace.
// The bool reports whether that kill fired, so Run doesn't blame memory. start
// runs beside the signals, because a guest may never answer it. A non-nil stdin
// copies input once start succeeds. A keyboard is in raw mode from then until wait
// returns, and Ctrl-C is a key of the process.
//
//nolint:cyclop,gocognit // One loop over all that can happen to a main process.
func wait(
	proc Process, start func() error, terminal Terminal, stdin io.Reader,
	signals <-chan workloads.Signal,
) (_ int, _ bool, err error) {
	//nolint:exhaustruct_v5 // Remaining fields hold wait state populated as events arrive.
	state := &mainWait{
		proc: proc, terminal: terminal, stdin: stdin,
		done: make(chan struct{}), started: make(chan error, 1),
	}

	defer func() {
		if state.killTimer != nil {
			state.killTimer.Stop()
		}

		if state.restore != nil {
			err = errors.Join(err, state.restore())
		}
	}()

	go state.run(start)

	for {
		select {
		case <-state.done:
			return state.finish()
		case instanceErr := <-state.started:
			state.started = nil

			attachErr := state.attach(instanceErr == nil)
			if attachErr != nil {
				return 0, false, attachErr
			}
		case sig := <-signals:
			sigErr := state.signal(sig)
			if sigErr != nil {
				return 0, false, sigErr
			}
		case inputErr := <-state.inputEnded:
			state.inputEnded = nil

			readErr := state.onInputErr(inputErr)
			if readErr != nil {
				return 0, false, readErr
			}
		case <-state.endDue:
			state.endDue = nil
			state.endInput(len(signals) == 0)
		}
	}
}

type mainWait struct {
	proc     Process
	terminal Terminal
	stdin    io.Reader

	exit        workloads.Exit
	waitErr     error
	interrupted bool
	killed      atomic.Bool
	killTimer   *time.Timer
	input       *inputReader
	inputEnded  <-chan error
	endDue      <-chan time.Time
	done        chan struct{}
	started     chan error
	restore     func() error // Set while the keyboard is in raw mode.
	panicked    any          // What run panicked with, for wait to pass on.
}

func (m *mainWait) run(start func() error) {
	defer close(m.done)
	// A panic here would end afakt with the terminal still in raw mode.
	defer func() { m.panicked = recover() }()

	instanceErr := start()
	m.started <- instanceErr

	if instanceErr != nil {
		m.waitErr = instanceErr

		return
	}

	m.exit, m.waitErr = m.proc.Wait()
}

func (m *mainWait) finish() (int, bool, error) {
	if m.panicked != nil {
		panic(m.panicked)
	}

	if m.waitErr != nil && m.input != nil {
		m.waitErr = fmt.Errorf("%w%s", m.waitErr, m.input.missing())
	}

	return m.exit.Code, m.killed.Load(), errors.Join(m.waitErr)
}

func (m *mainWait) attach(running bool) error {
	keys, terminal := m.stdin.(keyboard)

	switch {
	case !running: // Wait returns why.
	case terminal: // Also after a signal: the program got it, and may go on.
		return m.openKeyboard(keys)
	case !m.interrupted && m.stdin != nil:
		m.input = passInput(m.stdin, m.proc.Stdin())
		m.inputEnded = m.input.ended
	}

	return nil
}

func (m *mainWait) openKeyboard(keys keyboard) error {
	gone := make(chan error, 1)

	restore, err := console(context.Background(), m.terminal, keys.Reader, m.proc, nil,
		func(failed error) {
			// A write fails once the program has ended, and its status says how.
			if errors.Is(failed, errTerminalRead) {
				gone <- failed
			}
		})
	if err != nil {
		// Without its terminal, the program would wait for keys forever.
		return errors.Join(err, m.proc.Signal(workloads.Kill))
	}

	m.restore, m.inputEnded = restore, gone

	return nil
}

func (m *mainWait) signal(sig workloads.Signal) error {
	if m.interrupted {
		return interruption(stoppedWaiting)
	}

	m.interrupted = true
	if m.input != nil {
		m.input.stopped.Store(true)
	}

	// The send must not delay a second interrupt.
	go func() { _ = m.proc.Signal(sig) }()

	if sig == workloads.Terminate {
		m.killTimer = time.AfterFunc(termGrace, func() {
			m.killed.Store(true)
			_ = m.proc.Signal(workloads.Kill)
		})
	}

	return nil
}

func (m *mainWait) onInputErr(inputErr error) error {
	// The terminal is gone. The supervisor hangs the program up once afakt is.
	if m.restore != nil {
		return fmt.Errorf("%s: %w", stoppedWaiting, inputErr)
	}

	if inputErr != nil && m.input != nil {
		return errors.Join(
			fmt.Errorf("read standard input: %w%s", inputErr, m.input.missing()),
			m.proc.Signal(workloads.Kill),
		)
	}

	m.endDue = time.After(endDelay)

	return nil
}

func (m *mainWait) endInput(noPendingSignal bool) {
	if noPendingSignal && !m.interrupted && m.input != nil {
		m.input.end()
	}
}
