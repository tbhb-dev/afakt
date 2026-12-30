// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Folder is the state folder of the workload with this ID.
func (p Provider) Folder(workloadID string) string {
	return filepath.Join(p.State, fmt.Sprintf("%x", sha256.Sum256([]byte(workloadID)))[:24])
}

func readBoot(dir string) (boot, error) {
	var record boot

	//nolint:gosec // The record lives in the private workload directory.
	data, err := os.ReadFile(filepath.Join(dir, bootRecord))
	if err == nil {
		//nolint:musttag // Private launch schema shared with the supervisor.
		err = json.Unmarshal(data, &record)
	}

	if err != nil {
		return record, fmt.Errorf("boot record: %w", err)
	}

	return record, nil
}
