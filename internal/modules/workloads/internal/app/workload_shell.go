// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// Terminal is what a session needs from the terminals on this computer. It fails
// for a stdin that isn't one.
type Terminal interface {
	Size(ctx context.Context, stdin io.Reader) (workloads.TerminalSize, error)
	// Raw puts the terminal in raw mode until Restore. The end of ctx changes nothing.
	Raw(ctx context.Context, stdin io.Reader) (Console, error)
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

// killWait is how long a restored terminal waits for the last size to reach the
// workload.
const killWait = 500 * time.Millisecond

var errLeft = errors.New("left the shell")

// console puts the terminal in raw mode, and passes its keys and window sizes to
// proc until ctx ends. With keys, the leave keys end the input with errLeft. An
// input that ends by itself goes to failed. The returned function ends both and
// restores the terminal.
func console(
	ctx context.Context, terminal Terminal, stdin io.Reader, proc Process, keys *keyWatch,
	failed func(error),
) (func() error, error) {
	raw, err := terminal.Raw(ctx, stdin)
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

		followSize(ctx, terminal, stdin, raw.Changes(), proc)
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
func usableSize(ctx context.Context, terminal Terminal, stdin io.Reader) *workloads.TerminalSize {
	size, err := terminal.Size(ctx, stdin)
	if err != nil || size.Rows == 0 || size.Columns == 0 {
		return nil
	}

	return &size
}

// followSize sends the window's size to proc, now and after each change, until ctx
// ends. The window can already have changed while the shell started. A size that's out
// of date when its turn comes is never sent.
func followSize(
	ctx context.Context, terminal Terminal, stdin io.Reader, changed <-chan struct{},
	proc Process,
) {
	for ctx.Err() == nil { // A change can wait beside the end of ctx.
		if size := usableSize(ctx, terminal, stdin); size != nil {
			_ = proc.Resize(*size) // The program also works with the old size.
		}

		select {
		case <-changed:
		case <-ctx.Done():
			return
		}
	}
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
