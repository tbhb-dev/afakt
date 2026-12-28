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
	"strconv"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

const exitedRecord = "exited" // Holds the status of a main process that ended.

// Stranded is a folder that doesn't say which workload it belongs to. Its disks stay.
type Stranded struct {
	Dir    string
	Reason error
}

// Folder is the state folder of the workload with this ID.
func (p Provider) Folder(workloadID string) string {
	return filepath.Join(p.State, fmt.Sprintf("%x", sha256.Sum256([]byte(workloadID)))[:24])
}

// Exited reports whether the main process of a workload has ended, and if so
// its exit status.
func (p Provider) Exited(workloadID string) (int, bool, error) {
	return readExit(p.Folder(workloadID))
}

func readExit(dir string) (int, bool, error) {
	data, err := os.ReadFile(filepath.Clean(filepath.Join(dir, exitedRecord)))
	if errors.Is(err, os.ErrNotExist) {
		return 0, false, nil
	}

	if err != nil {
		return 0, false, errors.Join(err)
	}

	status, err := strconv.Atoi(string(data))

	return status, err == nil, errors.Join(err)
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

// refuseLost rejects a folder that keeps the disks of a lost workload.
func refuseLost(dir string) error {
	_, err := os.Lstat(filepath.Join(dir, "managed"))
	if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%w: the workload is lost and %s keeps its disks; "+
			"remove that folder to discard them", workload.ErrStopped, dir)
	}

	return nil
}
