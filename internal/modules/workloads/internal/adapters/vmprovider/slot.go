// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider/osdrivers"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

// workerLockInstance begins the name of the lock of each worker's slot.
const workerLockInstance = ".worker-"

func (p Provider) workerLock(name string) string {
	return filepath.Join(p.State, workerLockInstance+name)
}

// HeldSlots tries the lock of each worker's slot in the state folder once, without
// waiting, and lets go of it at once. It returns the workload of each one that a
// supervisor holds, also those of names that the worker had before. It creates and
// deletes no file. An error says which lock it couldn't try or read.
func (p Provider) HeldSlots() ([]string, error) {
	entries, err := os.ReadDir(p.State)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}

	var held []string

	failed := []error{err}

	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), workerLockInstance) {
			continue
		}

		workloadID, busy, err := trySlot(filepath.Join(p.State, entry.Name()))
		if busy {
			held = append(held, workloadID)
		}

		failed = append(failed, err)
	}

	return held, errors.Join(failed...)
}

// trySlot reports whether someone holds the lock at path, and the workload that the
// file names.
func trySlot(path string) (string, bool, error) {
	// A shared lock, so that two lookers never see each other as a supervisor.
	lock, err := files.TryLock(path, files.Shared)

	switch {
	case errors.Is(err, files.ErrLocked):
		workloadID, err := fs.ReadFile(os.DirFS(filepath.Dir(path)), filepath.Base(path))

		return string(workloadID), true, errors.Join(err)
	case errors.Is(err, os.ErrNotExist):
		// A link that leads nowhere is still there, and may hide a held lock.
		_, gone := os.Lstat(path)
		if errors.Is(gone, os.ErrNotExist) {
			return "", false, nil
		}

		return "", false, errors.Join(err, gone)
	case err != nil:
		return "", false, errors.Join(err)
	}

	return "", false, errors.Join(lock.Unlock())
}

// lockPastReaders takes the lock at path alone, and gives a reader that has it for an
// instant the time to let go.
func lockPastReaders(path string) (*files.Lock, error) {
	err := atomicfile.Create(path)
	if err != nil {
		return nil, errors.Join(err)
	}

	lock, err := files.TryLock(path, files.Exclusive)
	for range lockAttempts {
		if !errors.Is(err, files.ErrLocked) {
			break
		}

		time.Sleep(retryDelay)

		lock, err = files.TryLock(path, files.Exclusive)
	}

	return lock, errors.Join(err)
}

// startSupervisor keeps the named worker's slot locked across a worker crash.
// The supervisor inherits the owner lock, the attachment pipe, and the slot, in that order.
func (p Provider) startSupervisor(cmd *exec.Cmd, lock *files.Lock, workloadID string) error {
	lock.ShareWith(cmd)

	if p.client != nil {
		osdrivers.ShareLife(cmd, p.life)
	}

	if p.client != nil && p.client.Worker != "" {
		path := p.workerLock(p.client.Worker)

		slot, err := lockPastReaders(path)
		if err != nil {
			return fmt.Errorf("reserve worker slot: %w", err)
		}

		defer func() { _ = slot.Close() }()

		err = slot.Replace([]byte(workloadID))
		if err != nil {
			return fmt.Errorf("record worker workload: %w", err)
		}

		slot.ShareWith(cmd)
	}

	start := (*exec.Cmd).Start
	if p.start != nil {
		start = p.start
	}

	return errors.Join(osdrivers.StartError(start(cmd)))
}
