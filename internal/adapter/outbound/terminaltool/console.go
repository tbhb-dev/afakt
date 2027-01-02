// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package terminaltool

import (
	"context"
	"errors"
	"io"
	"os"
	"os/signal"
	"sync"
	"time"

	"golang.org/x/term"

	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/domain/workload"
	terminaldriver "go.tbhb.dev/afakt/internal/driver/terminal"
)

// keyWait is how long a read waits for a key.
const keyWait = 100 * time.Millisecond

// Terminal reaches the terminals on this computer.
type Terminal struct{}

var errNotTerminal = errors.New("the standard input isn't a terminal")

// descriptor is the file descriptor of stdin. Its caller finds out whether that's a
// terminal.
func descriptor(stdin io.Reader) (int, error) {
	file, ok := stdin.(*os.File)
	if !ok {
		return 0, errNotTerminal
	}

	return int(file.Fd()), nil
}

// Size returns the size of the terminal's window.
func (Terminal) Size(_ context.Context, stdin io.Reader) (workload.TerminalSize, error) {
	terminalFD, err := descriptor(stdin)
	if err != nil {
		return workload.TerminalSize{}, err
	}

	width, height, err := term.GetSize(terminalFD)

	//nolint:gosec // GetSize returns the kernel's unsigned 16-bit dimensions.
	return workload.TerminalSize{Rows: uint16(height), Columns: uint16(width)}, errors.Join(err)
}

// Raw puts the terminal in raw mode, and watches the size of its window. It refuses a
// terminal that a read can't wait for, and leaves that one as it is.
//
//nolint:ireturn // A session needs only what every console can do.
func (Terminal) Raw(_ context.Context, stdin io.Reader) (app.Console, error) {
	terminalFD, err := descriptor(stdin)
	if err != nil {
		return nil, err
	}

	err = terminaldriver.Check(terminalFD)
	if err != nil {
		return nil, errors.Join(err)
	}

	state, err := term.MakeRaw(terminalFD)
	if err != nil {
		return nil, errors.Join(err)
	}

	changes, stop := resizes()

	return console{terminalFD: terminalFD, state: state, changes: changes, stop: stop}, nil
}

// console is a terminal in raw mode.
type console struct {
	terminalFD int
	state      *term.State
	changes    <-chan struct{}
	stop       func()
}

func (c console) Read(_ context.Context, buffer []byte) (int, error) {
	count, err := terminaldriver.Read(c.terminalFD, keyWait, buffer)

	return count, errors.Join(err)
}

func (c console) Changes() <-chan struct{} { return c.changes }

func (c console) Restore(context.Context) error {
	c.stop()

	return errors.Join(term.Restore(c.terminalFD, c.state))
}

// Progress returns the standard error if a person sees it in a terminal, and otherwise
// nil, so scripts see nothing new.
func Progress() io.Writer {
	if !term.IsTerminal(int(os.Stderr.Fd())) {
		return nil
	}

	return os.Stderr
}

// resizes returns a channel that gets a value after the window's size changes, until
// stop. A value that nobody has taken yet also stands for the later changes.
func resizes() (<-chan struct{}, func()) {
	changes, signals := make(chan struct{}, 1), make(chan os.Signal, 1)

	if resized := terminaldriver.ResizeSignal(); resized != nil {
		signal.Notify(signals, resized)
	}

	go func() {
		for range signals {
			select {
			case changes <- struct{}{}:
			default:
			}
		}
	}()

	return changes, sync.OnceFunc(func() {
		signal.Stop(signals)
		close(signals)
	})
}
