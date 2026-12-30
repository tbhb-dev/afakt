// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import "go.tbhb.dev/afakt/internal/modules/workloads"

// HeldOn says whether the server still has a workload on a worker: it hasn't
// ended, and its disks are there or its open start is claimed there. open is nil
// without an open start.
func HeldOn(workload workloads.WorkloadRecord, open *StartRecord, worker string) bool {
	if workload.State == workloads.WorkloadTerminated || workload.State == workloads.WorkloadLost {
		return false
	}

	return workload.WorkerID == worker ||
		open != nil && open.State == workloads.StartClaimed && open.WorkerID == worker
}

// RemovalEnding says how the removal of a worker ends the open start of a
// workload. A claimed start of the worker is lost. A start without a claim fails
// if it names the worker, or if its workload goes away with it. goes says that
// it does. Any other start stays as it is.
func RemovalEnding(start StartRecord, worker string, goes bool) (Ending, bool) {
	switch {
	case start.State == workloads.StartClaimed && start.WorkerID == worker:
		return Lost(Unconfirmed), true
	case start.WorkerID == worker || goes:
		return FailUnclaimed(NoWorkerFits), true
	default:
		var none Ending

		return none, false
	}
}
