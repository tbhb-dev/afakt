// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"fmt"

	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/faults"
)

// checkDisk refuses a new workload when the disk of folder doesn't have enough space.
func (s Service) checkDisk(folder string) error {
	free, err := s.DiskSpace.Free(folder)
	if err != nil {
		return fmt.Errorf("read the free space of the disk for workloads: %w", err)
	}

	return checkSpace(free)
}

// checkSpace refuses a new workload when its disk has less than
// [workload.MinFreeSpace] left.
func checkSpace(left uint64) error {
	if left >= workload.MinFreeSpace {
		return nil
	}

	const (
		gib   = 1 << 30
		tenth = 10
	)

	// Rounding down keeps a disk below the limit from showing the limit itself.
	tenths := left * tenth / gib

	//nolint:err113 // The fault gives it an identity.
	err := fmt.Errorf("the disk for workloads has %d.%d GiB free, and starting one needs %d GiB. "+
		"Free some space first. To see your workloads, run afakt workload list --local",
		tenths/tenth, tenths%tenth, workload.MinFreeSpace/gib)

	return faults.Wrap(faults.MacDiskFull, "", err)
}
