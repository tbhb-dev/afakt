// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"errors"
	"time"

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
