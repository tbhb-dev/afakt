// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

// An instance whose boot fails before a command could run boots again. These
// count its boots, and clear the way for the next one.

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// maxBoots is the most boots that an instance gets. A boot that the end of its
// worker cuts off counts, too.
const maxBoots = 3

// attempted is the record of the latest boot of an instance. Each boot replaces
// it.
type attempted struct {
	marked

	Number int `json:"number"` // From 1 to maxBoots.
}

// readAttempted reads the record of the latest boot of instance. It's false for
// an instance that hasn't booted.
func readAttempted(dir string, instance ManagedInstance) (attempted, bool, error) {
	var record attempted

	found, err := readRecord(dir, attemptRecord, &record)
	if err != nil || !found {
		return record, found, err
	}

	if record.ManagedInstance != instance || record.Boot == "" ||
		record.Number < 1 || record.Number > maxBoots {
		return record, true, fmt.Errorf("record %s of %s: %w", attemptRecord, dir, errContradiction)
	}

	return record, true, nil
}

// countBoot stores that the boot with this number begins, under a new identity.
func (p Provider) countBoot(dir string, instance ManagedInstance, number int) error {
	data, err := json.Marshal(attempted{
		marked: marked{ManagedInstance: instance, Boot: rand.Text()}, Number: number,
	})
	if err != nil {
		return errors.Join(err)
	}

	// Replace and not Record, which would take the count with it on a failure.
	return errors.Join(p.records.Replace(filepath.Join(dir, attemptRecord), data))
}

// clearFailedBoot deletes what a failed boot has left in dir, whose lock the
// caller holds, once its virtual machine is proven gone. It fails with errNotDue
// while that may run. No command ran, so the disks have nothing of the
// workload's, and the next boot makes them new. A disk that a boot left half
// formatted isn't blank, and would never get formatted.
func clearFailedBoot(ctx context.Context, dir string) error {
	err := discardBoot(dir)
	if err != nil {
		return err
	}

	proven, err := gone(ctx, dir)
	if err == nil && !proven {
		err = errNotDue
	}

	if err != nil {
		return err
	}

	// The next boot makes each of these, and none replaces one that's there.
	for _, name := range []string{scratchDisk, workspaceDisk, imageFile, vmImageFile} {
		err = os.Remove(filepath.Join(dir, name))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return errors.Join(err)
		}
	}

	return nil
}
