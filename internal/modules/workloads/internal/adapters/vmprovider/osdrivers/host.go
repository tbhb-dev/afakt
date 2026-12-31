// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package osdrivers has what this host system does in its own way for the VM
// provider: whether it can run workloads from the server, the VM image that it
// boots, and how a supervisor stays when the worker's service stops.
package osdrivers

import (
	"context"
	"os/exec"
)

// CheckWorkloads returns the reason why this system can't run workloads, or nil.
func CheckWorkloads() error { return checkWorkloads() }

// VMImageName returns the name of the VM image that this system boots on a
// processor of the architecture arch.
func VMImageName(arch string) string { return vmImageName(arch) }

// LeaveService makes command, which isn't started yet, run outside the service of
// this program, so that a stop of the service doesn't end it. On Linux, it starts
// in a transient systemd scope of its own with the name unit. Elsewhere, a detached
// program leaves by itself. An error says why command stays in the service, and
// leaves it as it was.
func LeaveService(ctx context.Context, command *exec.Cmd, unit string) error {
	return leaveService(ctx, command, unit)
}
