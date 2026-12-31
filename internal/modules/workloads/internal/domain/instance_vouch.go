// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import "go.tbhb.dev/afakt/internal/modules/workloads"

// AskerRefusal says why the server vouches for no instance to a worker that asks
// in run, or nil. worker is its row. Ask it before any look at an instance, so that
// the answer says nothing about one. A run that's newer than the row's passes,
// although no report of it has arrived.
func AskerRefusal(worker WorkerRow, run int64) error {
	switch {
	case worker.Removed:
		return workloads.ErrClaimRefused
	case run < worker.Run:
		return workloads.ErrRunSuperseded
	default:
		return nil
	}
}

// VouchRefusal says why the server doesn't vouch for instance to the worker with
// this ID, or nil. It doesn't depend on the run of the claim, or on a stop. Only
// the worker that had claimed an instance learns that it has ended.
func VouchRefusal(instance InstanceRecord, workerID string) error {
	switch {
	case instance.WorkerID != workerID || instance.ClaimedAt.IsZero():
		return workloads.ErrClaimRefused
	case instance.State == workloads.InstanceEnded:
		return workloads.ErrInstanceEnded
	default:
		return nil
	}
}
