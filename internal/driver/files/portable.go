// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const private = 0o600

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
// ends. It calls try at least once. The drivers wait for a lock this way, because
// nothing can cancel a wait inside the kernel.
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

// Create ensures that a lock file exists at path. It leaves an existing one as is.
func Create(path string) error {
	// An exclusive create never opens an existing file, which might be locked.
	//nolint:gosec // The caller chose its own folder.
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL, private)
	if errors.Is(err, os.ErrExist) {
		return nil
	}

	if err == nil {
		err = file.Close()
	}

	return wrap("create the lock", err)
}

// Replace writes data to path. A reader sees the old file or the whole new one. On
// Linux and macOS, only this account can read it. On Windows, it gets the rights of
// its folder, which the files driver can close. The name of the temporary file starts
// with a dot and has no known ending, so launchd and systemd never load one that a
// crash left behind.
func Replace(path string, data []byte) error {
	// CreateTemp makes a private file, except on Windows.
	file, err := os.CreateTemp(filepath.Dir(path), ".new-*")
	if err != nil {
		return wrap("replace", err)
	}

	defer func() { _ = os.Remove(file.Name()) }() // Nothing is left after the rename.

	_, written := file.Write(data)

	err = errors.Join(written, file.Sync(), file.Close())
	if err == nil {
		err = os.Rename(file.Name(), path)
	}

	return wrap("replace", err)
}

func wrap(what string, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}

	return nil
}
