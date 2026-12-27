// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// Terminal is what a session needs from the terminals on this computer. A terminal
// is a file descriptor.
type Terminal interface {
	Size(ctx context.Context, terminalFD int) (workload.TerminalSize, error)
	// Raw puts the terminal in raw mode until Restore. The end of ctx changes nothing.
	Raw(ctx context.Context, terminalFD int) (Console, error)
}

// Console is a terminal in raw mode.
type Console interface {
	// Read returns 0 and no error if no key comes for a moment, so its caller can end
	// between two keys.
	Read(ctx context.Context, buffer []byte) (int, error)
	// Changes gets a value after the window's size changes. One value can stand for
	// more than one change.
	Changes() <-chan struct{}
	// Restore gives the terminal its old mode again, and ends Changes.
	Restore(ctx context.Context) error
}

// Shell opens a terminal in a live workload. stdin is that terminal. A signal on
// signals ends the wait for the start of the shell.
func Shell(ctx context.Context, local Local, terminal Terminal, workloadID, terminalType string,
	stdin *os.File, stdout, stderr io.Writer, signals <-chan os.Signal,
) (int, error) {
	// The terminal isn't in raw mode yet, so Ctrl-C cancels ctx.
	guest, err := await(ctx, nil, func() (port.Guest, error) {
		return enter(ctx, local, workloadID)
	})
	if err != nil {
		return 0, err
	}

	code, err := interact(ctx, guest, terminal, terminalType, stdin, stdout, stderr, signals)
	if err != nil || code != killedStatus {
		return code, err
	}

	return code, whyKilled(ctx, local, workloadID, code, nil)
}

// killWait is how long shell waits for the workload to take the kill of a shell
// that nobody can get back to.
const killWait = 500 * time.Millisecond

var errLeft = errors.New("left the shell")

const loginShell = `export TERM="${1:-dumb}"
shell=$(awk -F: -v uid="$(id -u)" '$3 == uid {print $7; exit}' /etc/passwd)
[ -x "$shell" ] || shell=/bin/sh
exec "$shell" -l`

func shellCommand(terminalType string, size workload.TerminalSize) workload.Command {
	return workload.Command{
		TTY:  true,
		Args: []string{"/bin/sh", "-c", loginShell, "sh", terminalType},
		Env:  nil,
		Dir:  "",
		Size: &size,
	}
}

func interact(caller context.Context, guest port.Guest, terminal Terminal, terminalType string,
	stdin *os.File, stdout, stderr io.Writer, signals <-chan os.Signal,
) (_ int, err error) {
	terminalFD := int(stdin.Fd())

	size, err := terminal.Size(caller, terminalFD)
	if err != nil {
		return 0, errors.Join(err)
	}

	ctx, cancel := context.WithCancelCause(caller)
	defer cancel(nil)

	// In raw mode, Ctrl-C is only a byte, and nobody reads it before the shell
	// runs. Until then, it cancels ctx.
	proc, err := begin(ctx, signals, func() { cancel(nil) }, func() (port.Process, error) {
		return guest.Start(ctx, shellCommand(terminalType, size), stdout, stderr)
	})
	if err != nil {
		return 0, errors.Join(err)
	}

	var inputErr error

	restore, err := console(ctx, terminal, terminalFD, proc, new(keyWatch), func(failed error) {
		inputErr = failed
		cancel(failed)
	})
	if err != nil {
		// Without its terminal, the shell would stay in the workload.
		return 0, errors.Join(err, proc.Signal(workload.Kill))
	}
	defer func() { err = errors.Join(err, restore()) }()

	exit, err := proc.Wait()
	if err != nil && ctx.Err() != nil {
		err = killUnreachable(caller, ctx, proc, err)
	}

	cancel(nil)

	_ = restore() // It waits for the input. The deferred call reports its error.

	// A write of local input can fail because the shell has just ended. Its
	// status stands, so an input error only explains a failed wait.
	if err != nil && !errors.Is(inputErr, errLeft) {
		err = errors.Join(err, inputErr)
	}

	return exit.Code, err
}

// console puts the terminal in raw mode, and passes its keys and window sizes to
// proc until ctx ends. With keys, the leave keys end the input with errLeft. An
// input that ends by itself goes to failed. The returned function ends both and
// restores the terminal.
func console(
	ctx context.Context, terminal Terminal, terminalFD int, proc port.Process, keys *keyWatch,
	failed func(error),
) (func() error, error) {
	raw, err := terminal.Raw(ctx, terminalFD)
	if err != nil {
		return nil, errors.Join(err)
	}

	ctx, cancel := context.WithCancel(ctx)

	reading, sizing := make(chan struct{}), make(chan struct{})

	go func() {
		defer close(reading)

		err := copyInput(ctx, raw, proc.Stdin(), keys)
		if err != nil && ctx.Err() == nil {
			failed(err)
		}
	}()

	go func() {
		defer close(sizing)

		followSize(ctx, terminal, terminalFD, raw.Changes(), proc)
	}()

	return sync.OnceValue(func() error {
		cancel()
		<-reading // Or it could take the person's next keys.

		err := raw.Restore(context.WithoutCancel(ctx))
		// A size can wait as long as a program that reads no input runs.
		select {
		case <-sizing:
		case <-time.After(killWait):
		}

		return errors.Join(err)
	}), nil
}

// usableSize is the window's size, or nil if there's none to send. The guest would
// end the program's input after a zero.
func usableSize(ctx context.Context, terminal Terminal, terminalFD int) *workload.TerminalSize {
	size, err := terminal.Size(ctx, terminalFD)
	if err != nil || size.Rows == 0 || size.Columns == 0 {
		return nil
	}

	return &size
}

// followSize sends the window's size to proc, now and after each change, until ctx
// ends. The window can already have changed while the shell started. A size that's out
// of date when its turn comes is never sent.
func followSize(
	ctx context.Context, terminal Terminal, terminalFD int, changed <-chan struct{},
	proc port.Process,
) {
	for ctx.Err() == nil { // A change can wait beside the end of ctx.
		if size := usableSize(ctx, terminal, terminalFD); size != nil {
			_ = proc.Resize(*size) // The program also works with the old size.
		}

		select {
		case <-changed:
		case <-ctx.Done():
			return
		}
	}
}

// killUnreachable kills a shell that nobody can get back to, unless its terminal is
// gone. If the user left it, or the caller ended the wait for it, such as after a
// SIGTERM, that's an interruption. Otherwise, err stays.
func killUnreachable(caller, shell context.Context, proc port.Process, err error) error {
	// The shell goes on then, as it does if the hangup ends afakt first.
	if errors.Is(context.Cause(shell), errTerminalRead) {
		return interruption(stillRunning)
	}

	// A workload that doesn't answer must not keep the user waiting.
	select {
	case sent := <-async(func() (struct{}, error) {
		return struct{}{}, proc.Signal(workload.Kill)
	}):
		if sent.err != nil {
			return interruption(stillRunning)
		}
	case <-time.After(killWait):
		return interruption(stillRunning)
	}

	// The cause of a canceled caller can be another error than context.Canceled.
	if caller.Err() != nil || errors.Is(context.Cause(shell), errLeft) {
		return interruption(commandKill)
	}

	return err
}

// errTerminalRead marks a terminal that can't be read anymore, unlike a failed write.
var errTerminalRead = errors.New("read the terminal")

// copyInput reads the terminal until ctx ends, a read or a write fails, or, with
// keys, the user presses the leave keys. It doesn't write to dest itself: a write
// waits for a shell that takes no input, and the leave keys can come after that.
func copyInput(ctx context.Context, raw Console, dest io.Writer, keys *keyWatch) error {
	// waitingReads is how many reads of the terminal can wait for the shell.
	const waitingReads = 1024

	reads, failed := make(chan []byte, waitingReads), make(chan error, 1)

	go func() { failed <- writeInput(ctx, reads, dest) }()

	var buffer [4096]byte

	for ctx.Err() == nil {
		select {
		case err := <-failed:
			return err
		default:
		}

		count, err := raw.Read(ctx, buffer[:])
		if err != nil {
			return fmt.Errorf("%w: %w", errTerminalRead, err)
		}

		if count == 0 {
			continue
		}

		if keys.left(buffer[:count]) {
			return errLeft
		}

		select {
		case reads <- slices.Clone(buffer[:count]):
		case err := <-failed:
			return err
		case <-ctx.Done():
		}
	}

	return nil
}

// writeInput passes the reads on to the shell, until ctx ends or a write fails.
// After ctx, it leaves the reads that still wait.
func writeInput(ctx context.Context, reads <-chan []byte, dest io.Writer) error {
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case data := <-reads:
			_, err := dest.Write(data)
			if err != nil {
				return errors.Join(err)
			}
		}
	}

	return nil
}
