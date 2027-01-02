// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// checkSpace refuses a new workload when its disk has less than
// [domain.MinFreeSpace] left.
func checkSpace(faults Faults, left uint64) error {
	if left >= domain.MinFreeSpace {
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
		tenths/tenth, tenths%tenth, domain.MinFreeSpace/gib)

	return faults.DiskFull(err)
}
