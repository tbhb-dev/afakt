// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
	"golang.org/x/term"

	"go.tbhb.dev/afakt/internal/adapter/outbound/serverapi"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// WaitWorker waits for the last supervisor of this named worker.
func WaitWorker(ctx context.Context, log func(string, ...any), name string) error {
	local, err := provider(ctx)
	if err != nil {
		return err
	}

	return errors.Join(local.WaitWorker(ctx, log, name))
}

// withServerPull lets local start afakt's private image.
func withServerPull(local vmprovider.Provider) vmprovider.Provider {
	local.PullImage = serverPull(local.Progress)

	return local
}

// serverPull has the afakt server download the private image. It first says so on
// progress, if there is one. It reads the server's socket from the configuration only
// when it's called, so that no other image needs it.
func serverPull(progress io.Writer) func(context.Context, string) (string, error) {
	return func(ctx context.Context, reference string) (string, error) {
		if progress != nil {
			// A line that didn't arrive is no reason to stop.
			_, _ = fmt.Fprintln(progress, "The afakt server is downloading the image.")
		}

		// The empty version is never compared with the server's.
		client := serverapi.New("", func() (string, error) {
			// The port only matters to a server.
			cfg, err := config.LoadFlags(nil, os.LookupEnv, 0, io.Discard)

			return cfg.Server.Socket, errors.Join(err)
		})

		return client.PullImage(ctx, reference)
	}
}

// Shell opens a terminal in a live local workload.
func (w Workloads) Shell(ctx context.Context, workloadID, terminalType string,
	stdin *os.File, stdout, stderr io.Writer,
) (int, error) {
	signals := make(chan os.Signal, 2) //nolint:mnd // A first and a second interrupt.

	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)

	// The terminal isn't in raw mode yet, so Ctrl-C cancels ctx.
	guest, err := await(ctx, nil, func() (port.Guest, error) {
		return enter(ctx, workloadID, w.answerWait)
	})
	if err != nil {
		return 0, err
	}

	code, err := interact(ctx, guest, terminalType, stdin, stdout, stderr, signals)
	if err != nil || code != killedStatus {
		return code, err
	}

	return code, explainKilled(ctx, workloadID, code, nil)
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

func interact(caller context.Context, guest port.Guest, terminalType string,
	stdin *os.File, stdout, stderr io.Writer, signals <-chan os.Signal,
) (_ int, err error) {
	terminalFD := int(stdin.Fd())

	size, err := windowSize(terminalFD)
	if err != nil {
		return 0, err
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

	restore, err := console(ctx, terminalFD, proc, new(keyWatch), func(failed error) {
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
	ctx context.Context, terminalFD int, proc port.Process, keys *keyWatch, failed func(error),
) (func() error, error) {
	state, err := term.MakeRaw(terminalFD)
	if err != nil {
		return nil, errors.Join(err)
	}

	ctx, cancel := context.WithCancel(ctx)

	reading, sizing := make(chan struct{}), make(chan struct{})

	go func() {
		defer close(reading)

		err := copyInput(ctx, terminalFD, proc.Stdin(), keys)
		if err != nil && ctx.Err() == nil {
			failed(err)
		}
	}()

	go func() {
		defer close(sizing)

		followSize(ctx, terminalFD, proc)
	}()

	return sync.OnceValue(func() error {
		cancel()
		<-reading // Or it could take the person's next keys.

		err := term.Restore(terminalFD, state)
		// A size can wait as long as a program that reads no input runs.
		select {
		case <-sizing:
		case <-time.After(killWait):
		}

		return errors.Join(err)
	}), nil
}

func windowSize(terminalFD int) (workload.TerminalSize, error) {
	width, height, err := term.GetSize(terminalFD)

	//nolint:gosec // GetSize returns the kernel's unsigned 16-bit dimensions.
	return workload.TerminalSize{Rows: uint16(height), Columns: uint16(width)}, errors.Join(err)
}

// usableSize is the window's size, or nil if there's none to send. The guest would
// end the program's input after a zero.
func usableSize(terminalFD int) *workload.TerminalSize {
	size, err := windowSize(terminalFD)
	if err != nil || size.Rows == 0 || size.Columns == 0 {
		return nil
	}

	return &size
}

// followSize sends the window's size to proc, now and after each change, until ctx
// ends. The window can already have changed while the shell started. A size that's out
// of date when its turn comes is never sent.
func followSize(ctx context.Context, terminalFD int, proc port.Process) {
	changed := make(chan os.Signal, 1)

	signal.Notify(changed, unix.SIGWINCH)
	defer signal.Stop(changed)

	for ctx.Err() == nil { // A change can wait beside the end of ctx.
		if size := usableSize(terminalFD); size != nil {
			_ = proc.Resize(*size) // The program also works with the old size.
		}

		select {
		case <-changed:
		case <-ctx.Done():
			return
		}
	}
}

// killUnreachable kills a shell that nobody can get back to. If the user left it,
// or the caller ended the wait for it, such as after a SIGTERM, that's an
// interruption. Otherwise, err stays.
func killUnreachable(caller, shell context.Context, proc port.Process, err error) error {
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
func copyInput(ctx context.Context, terminalFD int, dest io.Writer, keys *keyWatch) error {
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

		count, err := readInput(terminalFD, buffer[:])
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

// Poll keeps an idle terminal read interruptible when the guest exits. Without
// input, readInput returns 0 and no error.
func readInput(terminalFD int, buffer []byte) (int, error) {
	const pollMillis = 100

	//nolint:gosec // File descriptors are signed 32-bit integers on Darwin.
	fds := []unix.PollFd{{Fd: int32(terminalFD), Events: unix.POLLIN, Revents: 0}}

	ready, err := unix.Poll(fds, pollMillis)
	//nolint:err113 // x/sys returns the bare errno.
	if err == unix.EINTR || ready == 0 && err == nil {
		return 0, nil
	}

	if err != nil {
		return 0, errors.Join(err)
	}

	count, err := unix.Read(terminalFD, buffer)
	//nolint:err113 // x/sys returns the bare errno.
	if err == unix.EINTR {
		return 0, nil
	}

	if err != nil {
		return 0, errors.Join(err)
	}

	if count == 0 {
		return 0, io.EOF
	}

	return count, nil
}
