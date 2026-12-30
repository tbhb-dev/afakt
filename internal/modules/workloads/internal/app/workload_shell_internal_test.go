// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"io"
	"os"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// slowKill is a shell that answers a kill after a time.
type slowKill struct {
	Process

	delay time.Duration
}

func (p slowKill) Signal(workloads.Signal) error {
	time.Sleep(p.delay)

	return nil
}

// The wait for the kill ends after killWait.
func TestKillUnreachableWait(t *testing.T) {
	t.Parallel()

	for _, delay := range []time.Duration{0, killWait - 1, killWait + 1, time.Second} {
		synctest.Test(t, func(t *testing.T) {
			started := time.Now()
			proc := slowKill{Process: nil, delay: delay}

			ctx, cancel := context.WithCancelCause(t.Context())
			cancel(errLeft)

			err := killUnreachable(t.Context(), ctx, proc, io.ErrClosedPipe)
			took, want := time.Since(started), commandKill

			if delay > killWait {
				want = stillRunning
			}

			if err == nil || err.Error() != want || took != min(delay, killWait) {
				t.Errorf("kill answers after %v: error %v after %v", delay, err, took)
			}

			time.Sleep(time.Second) // The late signal ends inside the bubble.
		})
	}
}

// idle is a terminal without keys, which records the end of its raw mode.
type idle struct {
	restored []error // What each Restore finds in its context.
}

func (*idle) Size(context.Context, io.Reader) (workloads.TerminalSize, error) {
	return workloads.TerminalSize{Rows: 1, Columns: 1}, nil
}

//nolint:ireturn // Terminal.Raw returns the console.
func (i *idle) Raw(context.Context, io.Reader) (Console, error) { return i, nil }

func (*idle) Read(context.Context, []byte) (int, error) {
	time.Sleep(time.Millisecond)

	return 0, nil
}

func (*idle) Changes() <-chan struct{} { return nil }

func (i *idle) Restore(ctx context.Context) error {
	i.restored = append(i.restored, ctx.Err())

	return nil
}

// The end of the session's context doesn't keep the terminal in raw mode, and only
// the first call restores it.
func TestConsoleRestoresAfterEnd(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		terminal := new(idle)

		restore, err := console(
			ctx,
			terminal,
			nil,
			newQuietProcess(false),
			nil,
			func(failed error) {
				t.Errorf("the input ended: %v", failed)
			},
		)
		if err != nil {
			t.Fatal(err)
		}

		cancel()

		err = errors.Join(restore(), restore())
		if err != nil || len(terminal.restored) != 1 || terminal.restored[0] != nil {
			t.Errorf("restored with %v: %v", terminal.restored, err)
		}
	})
}

// lateKeys is a terminal whose only keys come once typed has a value.
type lateKeys struct {
	idle

	typed chan struct{}
}

//nolint:ireturn // Terminal.Raw returns the console.
func (l *lateKeys) Raw(context.Context, io.Reader) (Console, error) { return l, nil }

func (l *lateKeys) Read(ctx context.Context, buffer []byte) (int, error) {
	select {
	case <-l.typed:
		return copy(buffer, "late\n"), nil
	default:
		return l.idle.Read(ctx, buffer)
	}
}

// deafShell is a shell that takes no input and no signal. It ends by itself with
// status 3, but only after the failed input has canceled its context.
type deafShell struct {
	Process

	canceled <-chan struct{}
	typed    chan<- struct{}
}

func (deafShell) Stdin() io.WriteCloser               { return shut{} }
func (deafShell) Signal(workloads.Signal) error       { return io.ErrClosedPipe }
func (deafShell) Resize(workloads.TerminalSize) error { return nil }

func (d deafShell) Wait() (workloads.Exit, error) {
	d.typed <- struct{}{}

	<-d.canceled

	return workloads.Exit{Code: 3}, nil
}

// A write that fails because the shell has just ended doesn't hide the shell's status.
func TestShellKeepsStatusAfterInputError(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		terminal := &lateKeys{restored: nil, typed: make(chan struct{}, 1)}
		guest := copyTestGuest{Guest: nil, start: func(
			ctx context.Context, _ workloads.Command, _, _ io.Writer,
		) (Process, error) {
			return deafShell{Process: nil, canceled: ctx.Done(), typed: terminal.typed}, nil
		}}
		// Only a killed shell needs the end of the main process as its reason.
		local := standIn{
			enter:  func(context.Context) (Guest, error) { return guest, nil },
			exited: func() (int, bool, error) { return 0, true, nil },
		}

		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()

		code, err := Shell(ctx, local, faultNames{}, terminal, "", "xterm",
			os.Stdin, io.Discard, io.Discard, nil)
		if code != 3 || err != nil || ctx.Err() != nil || len(terminal.restored) != 1 {
			t.Errorf("status %d, error %v, context %v, restored %d times",
				code, err, ctx.Err(), len(terminal.restored))
		}
	})
}
