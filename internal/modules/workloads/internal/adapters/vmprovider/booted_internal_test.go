// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"
)

var (
	errStart        = errors.New("the start failed")
	errNoHypervisor = errors.New("the hypervisor refused")
)

// A machine that didn't boot adds nothing to why the start failed, and leaves nothing to destroy.
func TestNoMachineBooted(t *testing.T) {
	t.Parallel()

	booting := &bootedMachine{
		start:   func(context.Context) (hypervisor.VM, error) { return nil, errNoHypervisor },
		machine: nil,
	}

	_, err := booting.boot(t.Context())
	if !errors.Is(err, errNoHypervisor) {
		t.Errorf("got %v", err)
	}

	err = booting.failed(t.Context(), errStart)
	if !errors.Is(err, errStart) || errors.Is(err, errEnded) {
		t.Errorf("got %v", err)
	}

	booting.destroy(t.Context())
}

// A booted machine says why the start failed only if it failed itself, and is destroyed.
func TestABootedMachine(t *testing.T) {
	t.Parallel()

	for reason, want := range map[workloads.VMExitReason]error{
		workloads.VMFailed:    errVMFailed,
		workloads.VMStopped:   errStart,
		workloads.VMDestroyed: errStart,
	} {
		machine := newEndingVM()
		machine.exited <- workloads.VMExit{Status: 0, Reason: reason}

		booting := &bootedMachine{
			start:   func(context.Context) (hypervisor.VM, error) { return machine, nil },
			machine: nil,
		}

		_, err := booting.boot(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		err = booting.failed(t.Context(), errStart)
		if !errors.Is(err, errEnded) || !errors.Is(err, want) {
			t.Errorf("%v: got %v", reason, err)
		}

		booting.destroy(t.Context())

		if !machine.destroyed.Load() {
			t.Errorf("%v: the machine is still there", reason)
		}
	}
}
