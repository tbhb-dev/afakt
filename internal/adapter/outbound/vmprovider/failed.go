// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	failedLogs = 5 // How many logs of failed starts stay.
	failedEnd  = ".failed.log"
)

// failedLog is where the log of a failed start stays. Listings read only folders,
// and a deletion takes only the workload's own log, so both leave this file alone.
func (p Provider) failedLog(dir string) string {
	return filepath.Join(cmp.Or(p.Logs, p.State), filepath.Base(dir)+failedEnd)
}

// failed adds to why a start failed where the log is and which files stayed.
// Call it only once the supervisor has ended, or if none has started.
func (handle *guest) failed(err error) error {
	err = cmp.Or(handle.failure, err)

	if handle.log != nil {
		keepErr := keepLog(handle.failedLog, handle.log)
		if keepErr == nil {
			err = fmt.Errorf("%w: its log is %s", err, handle.failedLog)
		} else {
			err = fmt.Errorf("%w: its log wasn't kept: %w", err, keepErr)
		}
	}

	if handle.left != nil {
		err = fmt.Errorf("%w: %w", err, handle.filesLeft(handle.left))
	}

	return err
}

// keepLog writes the log of a failed start to path, and deletes the oldest ones
// beside it.
func keepLog(path string, log []byte) error {
	err := os.WriteFile(path, log, privateFile)
	if err != nil {
		return errors.Join(err)
	}

	folder := filepath.Dir(path)
	kept, _ := os.ReadDir(folder) // Without a list, the next failed start cleans up.

	kept = slices.DeleteFunc(kept, func(entry os.DirEntry) bool {
		return !strings.HasSuffix(entry.Name(), failedEnd)
	})
	slices.SortFunc(kept, func(a, b os.DirEntry) int { return written(b).Compare(written(a)) })

	for _, old := range kept[min(failedLogs, len(kept)):] {
		_ = os.Remove(filepath.Join(folder, old.Name()))
	}

	return nil
}

// written is the zero time for a file that another failed start just deleted.
func written(entry os.DirEntry) time.Time {
	info, err := entry.Info()
	if err != nil {
		return time.Time{}
	}

	return info.ModTime()
}
