// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"io"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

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
