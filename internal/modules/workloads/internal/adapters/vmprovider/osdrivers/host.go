// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package osdrivers has what this host system does in its own way for the VM
// provider: whether it can run workloads from the server, the VM image that it
// boots, and how a supervisor starts.
package osdrivers

import (
	"context"
	"os"
	"os/exec"
)

// CheckWorkloads returns the reason why this system can't run workloads, or nil.
func CheckWorkloads() error { return checkWorkloads() }

// ShareLife passes life, the pipe that a worker writes into, to command. Call it
// before the start, and after what else command inherits in order.
func ShareLife(command *exec.Cmd, life *os.File) { shareLife(command, life) }

// Life returns the pipe that [ShareLife] passed to this program, and keeps it from
// every program that this one starts.
func Life() *os.File { return life() }

// StartError says what a refused start of a detached program means, where the
// system's own words don't. It returns nil for nil.
func StartError(err error) error { return startError(err) }

// VMImageName returns the name of the VM image that this system boots on a
// processor of the architecture arch.
func VMImageName(arch string) string { return vmImageName(arch) }

// LeaveService makes command, which isn't started yet, run outside the service of
// this program, so that a stop of the service doesn't end it. On Linux, it starts in
// a systemd scope of its own with the name unit. Elsewhere, a detached program has
// left already. An error says why command stays, and leaves it as it was.
func LeaveService(ctx context.Context, command *exec.Cmd, unit string) error {
	return leaveService(ctx, command, unit)
}
