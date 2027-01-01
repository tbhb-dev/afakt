// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"errors"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// awaitLast waits for the end of the session of a VM that has ended. A forced stop ends the wait.
func awaitLast(forced context.Context, ended <-chan struct{}) {
	select {
	case <-ended:
	case <-forced.Done():
	case <-time.After(lastLimit):
	}
}

// awaitReason waits for a reason to end the VM. It returns nil for a request,
// and keeps the VM's exit value if the VM ended by itself.
func awaitReason(
	exited <-chan workloads.VMExit, guest Session, stopping *halt,
) (workloads.VMExit, bool, error) {
	var none workloads.VMExit

	select {
	case <-stopping.stopped.Done():
		return none, false, nil
	case <-guest.Ended():
		return none, false, errors.Join(guest.Err())
	case exit := <-exited:
		return exit, true, errVMEnded
	}
}

// awaitEnd waits for the VM to end by itself. A forced stop ends the wait.
func awaitEnd(
	forced context.Context, exited <-chan workloads.VMExit, limit time.Duration,
) (workloads.VMExit, bool) {
	// An end that's already there counts, even once the wait is over.
	select {
	case exit := <-exited:
		return exit, true
	default:
	}

	if limit > 0 {
		select {
		case exit := <-exited:
			return exit, true
		case <-forced.Done():
		case <-time.After(limit):
		}
	}

	var none workloads.VMExit

	return none, false
}
