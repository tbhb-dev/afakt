// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"
)

const pollLock = 20 * time.Millisecond

// ErrLocked reports a lock that someone else holds.
var ErrLocked = errors.New("the file is locked")

// Mode says whether a lock admits other holders.
type Mode int

// [Shared] locks coexist. An [Exclusive] lock is alone.
const (
	Shared Mode = iota
	Exclusive
)

// Poll calls try until it returns something other than [ErrLocked], or until ctx
// ends. It calls try at least once. WaitLock waits this way, because nothing can
// cancel a wait inside the kernel.
func Poll(ctx context.Context, try func() error) error {
	// ast-grep-ignore: fault-handling-003 -- Waits for a held lock, until the caller's context ends.
	for {
		err := try()
		if !errors.Is(err, ErrLocked) {
			return err
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("wait: %w", ctx.Err())
		case <-time.After(pollLock):
		}
	}
}

// Lock is a lock in hand. It ends when every process that holds it has let go.
type Lock struct{ file *os.File }

// TryLock takes the lock on the file at path without waiting. It returns
// [ErrLocked] when someone else holds it, and [os.ErrNotExist] when there's no file.
func TryLock(path string, mode Mode) (*Lock, error) { return tryLock(path, mode) }

// WaitLock waits until it has the lock on the file at path, or until ctx ends.
// When ctx ends first, it returns that error and holds nothing. It returns
// [os.ErrNotExist] when there's no file.
func WaitLock(ctx context.Context, path string, mode Mode) (*Lock, error) {
	return waitLock(ctx, path, mode)
}

// Close closes this process's copy of the lock, for use after handing it to a
// child. A forked process keeps a copy until it runs its program, so call Unlock
// when the lock has to be free on return.
func (l *Lock) Close() error { return errors.Join(l.file.Close()) }

// Stat describes the locked file, wherever its path leads by now.
//
//nolint:wrapcheck // The error names the file.
func (l *Lock) Stat() (os.FileInfo, error) { return l.file.Stat() }
