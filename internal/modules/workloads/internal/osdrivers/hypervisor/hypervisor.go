// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package hypervisor defines the interface that starts virtual machines, and the
// stand-in for a system that has none yet.
package hypervisor

import (
	"context"
	"errors"
	"net"

	workloads "go.tbhb.dev/afakt/internal/modules/workloads"
)

// ErrNone says that this system can't run virtual machines yet.
var ErrNone = errors.New("afakt can't run virtual machines on this system yet")

// Driver starts VMs with one VMM.
type Driver interface {
	Name() string
	// CheckHost returns nil if this computer can run workloads with this driver,
	// and otherwise the error that says why not. It changes nothing.
	CheckHost(ctx context.Context) error
	// Start returns once the VMM runs, before the guest has connected. The VM
	// outlives ctx.
	Start(ctx context.Context, machine workloads.Machine) (VM, error)
}

// VM is one running VM.
type VM interface {
	// Guest is where this VM's guest connects. It closes when the VM ends.
	Guest() net.Listener
	// Destroy returns when nothing of the VM is left.
	Destroy(ctx context.Context) error
	// Exited delivers one value, when the VM has ended and nothing of it is left.
	Exited() <-chan workloads.VMExit
}

// Command is a mode of afakt-workload other than supervising a workload.
type Command func(ctx context.Context, args []string) error

// None is the driver of a system that has no hypervisor yet.
type None struct{}

// Name names the stand-in.
func (None) Name() string { return "none" }

// CheckHost returns ErrNone.
func (None) CheckHost(context.Context) error { return ErrNone }

// Start returns ErrNone and no VM.
//
//nolint:ireturn // The stand-in has the same method as every real Driver.
func (None) Start(context.Context, workloads.Machine) (VM, error) {
	return nil, ErrNone
}
