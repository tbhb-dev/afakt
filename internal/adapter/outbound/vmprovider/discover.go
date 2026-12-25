// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	lostRecord   = "lost"   // Marks a folder that's never to be booted again.
	exitedRecord = "exited" // Holds the status of a main process that ended.
)

var (
	errCrashed = errors.New("its supervisor is gone")
	errNoOwner = errors.New("it has no owner lock: a launch was cut short")
)

// Stranded is a workload folder that discovery couldn't adopt. Its disks stay.
type Stranded struct {
	Dir    string
	Reason error
	Dead   bool // No supervisor holds the owner lock.
}

// Folder is the state folder of the workload with this ID.
func (p Provider) Folder(workloadID string) string {
	return filepath.Join(p.State, fmt.Sprintf("%x", sha256.Sum256([]byte(workloadID)))[:24])
}

// Exited reports whether the main process of a workload has ended, and if so
// its exit status.
func (p Provider) Exited(workloadID string) (int, bool, error) {
	data, err := os.ReadFile(filepath.Join(p.Folder(workloadID), exitedRecord))
	if errors.Is(err, os.ErrNotExist) {
		return 0, false, nil
	}

	if err != nil {
		return 0, false, errors.Join(err)
	}

	status, err := strconv.Atoi(string(data))

	return status, err == nil, errors.Join(err)
}

// inspect reads one workload folder. It returns neither value for a terminated one.
func inspect(dir string) (*boot, *Stranded) {
	// A launch locks owner just after making its folder: let a new one do that.
	info, statErr := os.Stat(dir)
	if statErr == nil {
		time.Sleep(min(time.Second, time.Until(info.ModTime().Add(time.Second))))
	}

	_, err := os.Lstat(filepath.Join(dir, ownerLock))
	if errors.Is(err, os.ErrNotExist) {
		return nil, &Stranded{Dir: dir, Reason: errNoOwner, Dead: true}
	}

	live, err := liveSupervisor(dir)
	record, recordErr := readBoot(dir)

	switch {
	case errors.Is(err, workload.ErrStopped):
		return nil, &Stranded{Dir: dir, Reason: errors.Join(errCrashed, recordErr), Dead: true}
	case err != nil || live && recordErr != nil: // Never lost: a supervisor may hold the lock.
		return nil, &Stranded{Dir: dir, Reason: errors.Join(err, recordErr), Dead: false}
	case !live:
		return nil, nil
	}

	return &record, nil
}

func readBoot(dir string) (boot, error) {
	var record boot

	//nolint:gosec // The record lives in the private workload directory.
	data, err := os.ReadFile(filepath.Join(dir, "spec"))
	if err == nil {
		//nolint:musttag // Private launch schema shared with the supervisor.
		err = json.Unmarshal(data, &record)
	}

	if err != nil {
		return record, fmt.Errorf("boot record: %w", err)
	}

	return record, nil
}

// mark adds one file that keeps a dead folder from being booted again.
func (s *Stranded) mark() {
	if s.Dead {
		err := os.WriteFile(filepath.Join(s.Dir, lostRecord), nil, privateFile)
		// ast-grep-ignore: fault-handling-002 -- A known gap: only the log tells of it. tbhb-dev/afakt#918 closes it.
		if err != nil {
			slog.Error("lost file not written", "folder", s.Dir, "reason", err)
		}
	}
}

// refuseLost rejects a folder that keeps the disks of a lost workload.
func refuseLost(dir string) error {
	for _, name := range []string{lostRecord, "managed"} {
		_, err := os.Lstat(filepath.Join(dir, name))
		if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%w: the workload is lost and %s keeps its disks; "+
				"remove that folder to discard them", workload.ErrStopped, dir)
		}
	}

	return nil
}
