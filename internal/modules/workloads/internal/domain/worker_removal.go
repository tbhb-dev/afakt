// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import "go.tbhb.dev/afakt/internal/modules/workloads"

// HeldOn says whether the server still has a workload on a worker: it hasn't
// ended, and its disks are there or its open instance is claimed there. open is nil
// without an open instance.
func HeldOn(workload workloads.WorkloadRecord, open *InstanceRecord, worker string) bool {
	if workload.Phase == workloads.WorkloadTerminated || workload.Phase == workloads.WorkloadLost {
		return false
	}

	return workload.WorkerID == worker ||
		open != nil && open.State == workloads.InstanceClaimed && open.WorkerID == worker
}

// RemovalEnding says how the removal of a worker ends the open instance of a
// workload. A claimed instance of the worker is lost. An instance without a claim fails
// if it names the worker, or if its workload goes away with it. goes says that
// it does. Any other instance stays as it is.
func RemovalEnding(instance InstanceRecord, worker string, goes bool) (Ending, bool) {
	switch {
	case instance.State == workloads.InstanceClaimed && instance.WorkerID == worker:
		return Lost(Unconfirmed), true
	case instance.WorkerID == worker || goes:
		return FailUnclaimed(NoWorkerFits), true
	default:
		var none Ending

		return none, false
	}
}
