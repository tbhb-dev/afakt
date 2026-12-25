// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload

import (
	"context"
	"errors"
	"io"
	"os"
	"os/signal"
	"syscall"

	"golang.org/x/sys/unix"
	"golang.org/x/term"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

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

	return interact(ctx, guest, terminalType, stdin, stdout, stderr, signals)
}

const loginShell = `export TERM="${1:-dumb}"
shell=$(awk -F: -v uid="$(id -u)" '$3 == uid {print $7; exit}' /etc/passwd)
[ -x "$shell" ] || shell=/bin/sh
exec "$shell" -l`

func interact(caller context.Context, guest port.Guest, terminalType string,
	stdin *os.File, stdout, stderr io.Writer, signals <-chan os.Signal,
) (_ int, err error) {
	terminalFD := int(stdin.Fd())

	width, height, err := term.GetSize(terminalFD)
	if err != nil {
		return 0, errors.Join(err)
	}

	ctx, cancel := context.WithCancel(caller)
	defer cancel()

	//nolint:gosec // GetSize returns the kernel's unsigned 16-bit dimensions.
	command := workload.Command{
		TTY:  true,
		Args: []string{"/bin/sh", "-c", loginShell, "sh", terminalType},
		Env:  nil,
		Dir:  "",
		Size: &workload.TerminalSize{Rows: uint16(height), Columns: uint16(width)},
	}

	// In raw mode, Ctrl-C is only a byte, and nobody reads it before the shell
	// runs. Until then, it cancels ctx.
	proc, err := begin(ctx, signals, cancel, func() (port.Process, error) {
		return guest.Start(ctx, command, stdout, stderr)
	})
	if err != nil {
		return 0, errors.Join(err)
	}

	state, err := term.MakeRaw(terminalFD)
	if err != nil {
		// Without its terminal, the shell would stay in the workload.
		return 0, errors.Join(err, proc.Signal(workload.Kill))
	}
	defer func() { err = errors.Join(err, term.Restore(terminalFD, state)) }()

	input := make(chan error, 1)

	go func() {
		inputErr := copyInput(ctx, terminalFD, proc.Stdin())
		if ctx.Err() != nil {
			inputErr = nil
		}

		if inputErr != nil {
			cancel()
		}

		input <- inputErr
	}()

	exit, err := proc.Wait()
	if err != nil && ctx.Err() != nil {
		err = killUnreachable(caller, proc, err)
	}

	cancel()

	// A write of local input can fail because the shell has just ended. Its
	// status stands, so an input error only explains a failed wait.
	inputErr := <-input
	if err != nil {
		err = errors.Join(err, inputErr)
	}

	return exit.Code, err
}

// killUnreachable kills a shell that nobody can get back to. If the caller ended the
// wait for it, such as after a SIGTERM, that's an interruption. Otherwise, err stays.
func killUnreachable(caller context.Context, proc port.Process, err error) error {
	if proc.Signal(workload.Kill) != nil {
		return interruption(stillRunning)
	}

	if caller.Err() != nil {
		return interruption(commandKill)
	}

	return err
}

// Poll keeps an idle terminal read interruptible when the guest exits.
func copyInput(ctx context.Context, terminalFD int, dest io.Writer) error {
	const pollMillis = 100

	var buffer [4096]byte

	//nolint:gosec // File descriptors are signed 32-bit integers on Darwin.
	fds := []unix.PollFd{{Fd: int32(terminalFD), Events: unix.POLLIN, Revents: 0}}

	for ctx.Err() == nil {
		ready, err := unix.Poll(fds, pollMillis)
		//nolint:errorlint,err113 // x/sys returns the bare errno.
		if err == unix.EINTR || ready == 0 && err == nil {
			continue
		}

		if err != nil {
			return errors.Join(err)
		}

		count, err := unix.Read(terminalFD, buffer[:])
		//nolint:errorlint,err113 // x/sys returns the bare errno.
		if err == unix.EINTR {
			continue
		}

		if err != nil {
			return errors.Join(err)
		}

		if count == 0 {
			return io.EOF
		}

		_, err = dest.Write(buffer[:count])
		if err != nil {
			return errors.Join(err)
		}
	}

	return nil
}
