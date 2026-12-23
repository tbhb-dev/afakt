// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port

import (
	"context"
	"net"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// VMDriver starts VMs with one VMM.
type VMDriver interface {
	Name() string
	// Start returns once the VMM runs, before the guest has connected. The VM
	// outlives ctx.
	Start(ctx context.Context, machine workload.Machine) (VM, error)
}

// VM is one running VM.
type VM interface {
	// Guest is where this VM's guest connects. It closes when the VM ends.
	Guest() net.Listener
	// Destroy returns when nothing of the VM is left.
	Destroy(ctx context.Context) error
	// Exited delivers one value, when the VM has ended and nothing of it is left.
	Exited() <-chan workload.VMExit
}
