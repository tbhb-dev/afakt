// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

// How a boot's virtual machine ends.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"
)

// startFailed is the end of a boot whose supervisor failed to start the workload. machine is nil if the start failed
// before the machine booted.
func startFailed(ctx context.Context, machine hypervisor.VM, failed error) error {
	if machine == nil {
		return errors.Join(failed)
	}

	ended, _ := awaitEnd(ctx, machine.Exited(), powerLimit)
	if ended.Reason != workloads.VMFailed {
		// A guest powers itself off after its session, so that's no reason.
		ended.Reason = ""
	}

	return unasked(failed, ended)
}

// supervise ends the VM when someone asks, when the VM has ended by itself, or
// when the guest closes its end. A silent guest only gets a line in the log. An
// end that nobody asked for returns [errEnded] with the reason.
func supervise(machine hypervisor.VM, guest Session, stopping *halt, log io.Writer) error {
	watching, unwatch := context.WithCancel(context.WithoutCancel(stopping.forced))
	defer unwatch()

	go guest.Watch(watching, pingEvery, log)

	exit, ended, why := decide(machine.Exited(), guest, stopping)
	if why != nil {
		_, _ = fmt.Fprintln(log, "ending the VM:", why)

		stopping.force()
	}

	saved := saveGuest(stopping.forced, guest, log)

	// A guest that saved gets a moment to power off.
	if !ended {
		wait := time.Duration(0)
		if saved {
			wait = powerLimit
		}

		exit, ended = awaitEnd(stopping.forced, machine.Exited(), wait)
	}

	if !ended {
		_, _ = fmt.Fprintln(log, "forcing the VM to stop")
	}

	// The hypervisor doesn't wait on the guest.
	err := machine.Destroy(context.WithoutCancel(stopping.forced))
	if !ended {
		exit, _ = awaitEnd(stopping.forced, machine.Exited(), 0)
	}

	stopping.settle(saved)

	if why != nil {
		return errors.Join(unasked(why, exit), err)
	}

	if exit.Reason == workloads.VMFailed {
		err = errors.Join(errVMFailed, err)
	}

	return errors.Join(err)
}

func saveGuest(ctx context.Context, guest Session, log io.Writer) bool {
	if ctx.Err() != nil {
		return false
	}

	err := guest.Save(ctx)
	// The log says why a save failed, unless a kill ended it.
	if err != nil && !errors.Is(err, context.Canceled) {
		_, _ = fmt.Fprintln(log, "save:", err)
	}

	return err == nil
}

// decide waits for a reason to end the VM, as [awaitReason] does, and then finds out what the end of a session was.
func decide(
	exited <-chan workloads.VMExit, guest Session, stopping *halt,
) (workloads.VMExit, bool, error) {
	exit, ended, why := awaitReason(exited, guest, stopping)

	switch {
	case ended:
		// The proxy gets a moment to send the last that it has.
		awaitLast(stopping.forced, guest.Ended())
	case errors.Is(why, ErrDisconnected) && !errors.Is(why, ErrProxyMemory):
		// The proxy can see the end of the hypervisor before the supervisor does.
		// A proxy that the supervisor ended for its memory needs no other explanation.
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
