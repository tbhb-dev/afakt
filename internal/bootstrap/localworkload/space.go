// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload

import (
	"fmt"

	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/faults"
)

// checkSpace refuses a new workload when the disk of folder has less than
// [workload.MinFreeSpace] left, or when free can't tell.
func checkSpace(folder string, free func(string) (uint64, error)) error {
	left, err := free(folder)
	if err != nil {
		return fmt.Errorf("read the free space of the disk for workloads: %w", err)
	}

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
	err = fmt.Errorf("the disk for workloads has %d.%d GiB free, and starting one needs %d GiB. "+
		"Free some space first. To see your workloads, run afakt workload list --local",
		tenths/tenth, tenths%tenth, workload.MinFreeSpace/gib)

	return faults.Wrap(faults.MacDiskFull, "", err)
}
