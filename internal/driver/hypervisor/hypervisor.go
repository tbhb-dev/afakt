// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package hypervisor names the interface that starts virtual machines, and the
// stand-in for a system that has none yet.
package hypervisor

import (
	"context"
	"errors"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// ErrNone says that this system can't run virtual machines yet.
var ErrNone = errors.New("afakt can't run virtual machines on this system yet")

// Driver starts one virtual machine at a time.
type Driver = port.VMDriver

// Machine describes a virtual machine to boot.
type Machine = workload.Machine

// Command is a mode of afakt-workload other than supervising a workload.
type Command func(ctx context.Context, args []string) error

// None is the driver of a system that has no hypervisor yet.
type None struct{}

// Name names the stand-in.
func (None) Name() string { return "none" }

// Start returns ErrNone and no VM.
//
//nolint:ireturn // The VMDriver port returns the VM port.
func (None) Start(context.Context, workload.Machine) (port.VM, error) {
	return nil, ErrNone
}
