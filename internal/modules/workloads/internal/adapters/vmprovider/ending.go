// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"errors"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// decide waits for a reason to end the VM, as [awaitReason] does, and then finds out what the end of a session was.
func decide(
	exited <-chan workloads.VMExit, guest Session, stopping *halt,
) (workloads.VMExit, bool, error) {
	exit, ended, why := awaitReason(exited, guest, stopping)

	switch {
	case ended:
		// The proxy gets a moment to send the last that it has.
		awaitLast(stopping.forced, guest.Ended())
	case errors.Is(why, ErrDisconnected):
		// The proxy can see the end of the hypervisor before the supervisor does.
		exit, ended = awaitEnd(stopping.forced, exited, lastLimit)

		switch {
		case ended:
			why = errVMEnded
		case stopping.stopped.Err() != nil:
			why = nil // The stop ends the connection.
		}
	}

	return exit, ended, why
}

// awaitLast waits for the end of the session of a VM that has ended. A forced stop ends the wait.
func awaitLast(forced context.Context, ended <-chan struct{}) {
	select {
	case <-ended:
	case <-forced.Done():
	case <-time.After(lastLimit):
	}
}

// awaitReason waits for a reason to end the VM. It returns nil for a request,
// and keeps the VM's exit value if the VM ended by itself. A VM that ends takes
// its guest's connection along, so a lost connection first waits for the exit.
func awaitReason(
	exited <-chan workloads.VMExit, guest Session, stopping *halt,
) (workloads.VMExit, bool, error) {
	var none workloads.VMExit

	select {
	case <-stopping.stopped.Done():
		return none, false, nil
	case exit := <-exited:
		return exit, true, errVMEnded
	case <-guest.Ended():
	}

	why := errors.Join(guest.Err())
	// The supervisor ended the proxy itself, so that needs no other explanation. A lost connection that the proxy
	// reported gets its wait in [decide].
	if why == nil || errors.Is(why, ErrProxyMemory) || errors.Is(why, ErrDisconnected) {
		return none, false, why
	}

	select {
	case exit := <-exited:
		return exit, true, errVMEnded
	case <-stopping.stopped.Done():
	case <-time.After(exitWait):
	}

	return none, false, why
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
