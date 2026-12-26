// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"errors"
	"io"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// slowKill is a shell that answers a kill after a time.
type slowKill struct {
	port.Process

	delay time.Duration
}

func (p slowKill) Signal(workload.Signal) error {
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

func (*idle) Size(context.Context, int) (workload.TerminalSize, error) {
	return workload.TerminalSize{Rows: 1, Columns: 1}, nil
}

//nolint:ireturn // Terminal.Raw returns the console.
func (i *idle) Raw(context.Context, int) (Console, error) { return i, nil }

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

		restore, err := console(ctx, terminal, 0, newQuietProcess(false), nil, func(failed error) {
			t.Errorf("the input ended: %v", failed)
		})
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
