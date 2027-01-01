// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"errors"
	"net"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"
)

var errNoMachine = errors.New("the workload started without a virtual machine")

// bootedMachine is the virtual machine of a boot. It's there once the supervisor has had it boot.
type bootedMachine struct {
	start   func(context.Context) (hypervisor.VM, error)
	machine hypervisor.VM
}

// boot is what [Boot.Machine] does.
func (b *bootedMachine) boot(ctx context.Context) (net.Listener, error) {
	machine, err := b.start(ctx)
	if err != nil {
		return nil, errors.Join(err)
	}

	b.machine = machine

	return machine.Guest(), nil
}

// failed is why the workload's start failed. A machine that booted may say more about it.
func (b *bootedMachine) failed(ctx context.Context, why error) error {
	if b.machine == nil {
		return why
	}

	ended, _ := awaitEnd(ctx, b.machine.Exited(), powerLimit)
	if ended.Reason != workloads.VMFailed {
		// A guest powers itself off after its session, so that's no reason.
		ended.Reason = ""
	}

	return unasked(why, ended)
}

// destroy leaves nothing of a machine that booted.
func (b *bootedMachine) destroy(ctx context.Context) {
	if b.machine != nil {
		_ = b.machine.Destroy(context.WithoutCancel(ctx))
	}
}
