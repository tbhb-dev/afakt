// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"errors"
	"os/exec"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider/osdrivers"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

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

// startSupervisor starts cmd with the owner lock, which it keeps without its worker,
// and the worker's pipe, in that order.
func (p Provider) startSupervisor(cmd *exec.Cmd, lock *files.Lock) error {
	lock.ShareWith(cmd)

	if p.life != nil {
		osdrivers.ShareLife(cmd, p.life)
	}

	start := (*exec.Cmd).Start
	if p.start != nil {
		start = p.start
	}

	return errors.Join(osdrivers.StartError(start(cmd)))
}
