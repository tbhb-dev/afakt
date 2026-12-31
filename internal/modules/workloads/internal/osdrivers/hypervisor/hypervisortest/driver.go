// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package hypervisortest has a stand-in driver for tests of a supervisor's program.
package hypervisortest

import (
	"context"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"
)

// Driver boots nothing: it hands out the machine that it has.
type Driver struct {
	hypervisor.None

	Machine hypervisor.VM
}

// Start returns the driver's machine.
//
//nolint:ireturn // The fixture implements the VM provider's driver contract.
func (d Driver) Start(context.Context, workloads.Machine) (hypervisor.VM, error) {
	return d.Machine, nil
}
