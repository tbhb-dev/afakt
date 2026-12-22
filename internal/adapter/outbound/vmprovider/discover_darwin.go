// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

const lostRecord = "lost" // Marks a folder that's never to be booted again.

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

// inspect reads one workload folder. It returns neither value for a released one.
func inspect(dir string) (*boot, *Stranded) {
	_, err := os.Lstat(filepath.Join(dir, "owner"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, &Stranded{Dir: dir, Reason: errNoOwner, Dead: true}
	}

	live, err := liveSupervisor(dir)
	record, recordErr := readBoot(dir)

	switch {
	case errors.Is(err, workload.ErrStopped):
		return nil, &Stranded{Dir: dir, Reason: errors.Join(errCrashed, recordErr), Dead: true}
	case err != nil: // The lock can't be tested, so a supervisor may hold it.
		return nil, &Stranded{Dir: dir, Reason: err, Dead: false}
	case !live:
		return nil, nil
	case recordErr != nil: // A live supervisor is never lost.
		return nil, &Stranded{Dir: dir, Reason: recordErr, Dead: false}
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
		path := filepath.Join(s.Dir, lostRecord)
		s.Reason = errors.Join(s.Reason, os.WriteFile(path, nil, privateFile))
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
