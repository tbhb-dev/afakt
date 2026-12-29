// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package terminaltool_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/creack/pty"
	"pgregory.net/rapid"

	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/domain/workload"
	terminaldriver "go.tbhb.dev/afakt/internal/driver/terminal"
)

var errSize = errors.New("wrong size")

// resizing is a shell whose window changes.
type resizing struct {
	slave   *os.File
	self    *os.Process
	sent    chan workload.TerminalSize
	running atomic.Int32 // Calls of resize.
}

func newResizing(t *testing.T, slave *os.File) *resizing {
	t.Helper()

	self, err := os.FindProcess(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}

	return &resizing{
		slave: slave, self: self, sent: make(chan workload.TerminalSize), running: atomic.Int32{},
	}
}

// change also sends the signal, because the system does that only for a program that
// has this terminal as its own.
func (r *resizing) change(size workload.TerminalSize) error {
	return errors.Join(
		pty.Setsize(r.slave, &pty.Winsize{Rows: size.Rows, Cols: size.Columns, X: 0, Y: 0}),
		r.self.Signal(terminaldriver.ResizeSignal()),
	)
}

// resize waits until the test takes the size, and always fails.
func (r *resizing) resize(ctx context.Context, size workload.TerminalSize) error {
	r.running.Add(1)
	defer r.running.Add(-1)

	select {
	case r.sent <- size:
	case <-ctx.Done():
		time.Sleep(200 * time.Millisecond) // The end waits for this, too.
	}

	return io.ErrClosedPipe
}

// arrives takes sizes until want. Only a resize that already ran can have an older one.
func (r *resizing) arrives(ctx context.Context, want workload.TerminalSize) error {
	var got workload.TerminalSize

	for range 2 {
		select {
		case got = <-r.sent:
		case <-ctx.Done():
			return errors.Join(ctx.Err())
		}

		if got == want {
			return nil
		}

		if got.Rows == 0 || got.Columns == 0 {
			break
		}
	}

	return fmt.Errorf("%w: got %v, want %v", errSize, got, want)
}

func (r *resizing) play(ctx context.Context, run *rapid.T) {
	var (
		newest workload.TerminalSize
		err    error
	)

	side := rapid.Uint16Range(0, 3)

	for range rapid.IntRange(1, 20).Draw(run, "changes") {
		newest.Rows, newest.Columns = side.Draw(run, "rows"), side.Draw(run, "columns")
		err = errors.Join(err, r.change(newest))
	}

	if newest.Rows > 0 && newest.Columns > 0 {
		err = errors.Join(err, r.arrives(ctx, newest))
	}

	if err != nil {
		run.Fatal(err)
	}
}

// The shell gets the window's newest size, also if that changed during the start, and
// never a zero. A resize that fails changes nothing, and none runs after the shell.
// The real terminal and signals rule out a synctest bubble.
func TestShellResize(t *testing.T) {
	t.Parallel()

	_, slave := openSized(t)
	early := workload.TerminalSize{Rows: 33, Columns: 100}
	shell := newResizing(t, slave)

	start := func(ctx context.Context, _ workload.Command, _ io.Writer) (app.Process, error) {
		_, writer := io.Pipe()

		wait := func() (workload.Exit, error) {
			err := shell.arrives(ctx, early)
			if err != nil {
				return workload.Exit{}, err
			}

			rapid.Check(t, func(run *rapid.T) { shell.play(ctx, run) })

			err = shell.change(early)

			for shell.running.Load() == 0 && ctx.Err() == nil {
				time.Sleep(time.Millisecond)
			}

			return workload.Exit{Code: 3}, err
		}

		return shellProcess{
			Process: nil, stdin: writer, wait: wait, killable: false,
			resize: func(size workload.TerminalSize) error { return shell.resize(ctx, size) },
		}, shell.change(early)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	guest := shellGuest{Guest: nil, start: start}

	code, err := interact(ctx, guest, slave, io.Discard, io.Discard, nil)
	if calls := shell.running.Load(); code != 3 || err != nil || ctx.Err() != nil || calls != 0 {
		t.Fatalf("status %d, error %v, %d calls still run", code, err, calls)
	}
}

// The program ends up with the window's last size, however many changes come
// before and after it runs. The real terminal and signals rule out a synctest bubble.
func TestRunSizes(t *testing.T) {
	t.Parallel()

	_, slave := openSized(t)
	window := newResizing(t, slave)

	rapid.Check(t, func(run *rapid.T) {
		changes := rapid.SliceOfN(rapid.Make[workload.TerminalSize]().Filter(
			func(size workload.TerminalSize) bool { return size.Rows > 0 && size.Columns > 0 },
		), 1, 5)
		early, late := changes.Draw(run, "during the start"), changes.Draw(run, "while it runs")
		sent := make(chan workload.TerminalSize, 64)
		proc, _, _ := newStandIn()
		last := late[len(late)-1]
		change := func(sizes []workload.TerminalSize) {
			for _, next := range sizes {
				_ = window.change(next) // A size that isn't set never arrives.
			}
		}
		proc.resize = func(got workload.TerminalSize) error {
			sent <- got

			return nil
		}
		proc.follow = func(*workload.TerminalSize, io.Writer) error {
			change(early)

			return nil
		}
		proc.wait = func() (workload.Exit, error) {
			change(late)

			var got workload.TerminalSize

			for limit := time.After(time.Second); got != last; {
				select {
				case got = <-sent:
				case <-limit:
					return workload.Exit{Code: 0}, fmt.Errorf("%w: got %v", errSize, got)
				}
			}

			return workload.Exit{Code: 0}, nil
		}

		_, err := attend(t.Context(), proc, slave, io.Discard, io.Discard, nil)
		if err != nil {
			run.Fatal(err)
		}
	})
}
