// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders/folderstest"
	"go.tbhb.dev/afakt/internal/platform/testutil/vmimagetest"
)

// startedAsSupervisor reports whether a worker started the test binary as its
// supervisor: without arguments, in a folder that has a boot record. A supervisor
// gets no variable of the worker's that could say so.
func startedAsSupervisor() bool {
	_, err := os.Stat("spec")

	return len(os.Args) == 1 && err == nil
}

// superviseWithoutAMachine is the supervisor's program with no hypervisor. It
// returns the program's exit status.
func superviseWithoutAMachine() int {
	err := Serve(nil, func(string) hypervisor.Driver { return lateDriver{None: hypervisor.None{}} })
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}

	return Status(err)
}

// lateDriver has no VM. It first gives the supervisor time to find its worker
// gone, which ends the start's context.
type lateDriver struct{ hypervisor.None }

//nolint:ireturn // The stand-in has the same method as every real Driver.
func (d lateDriver) Start(ctx context.Context, machine workloads.Machine) (hypervisor.VM, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(time.Second):
		return d.None.Start(ctx, machine)
	}
}

// A managed launch gives the supervisor its boot record, its log, the folder's
// lock and the worker's pipe in the way that this system takes them. So the
// supervisor starts, finds its worker there, and gets to the VM's start.
func TestLaunchReachesTheVM(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	provider := managedProvider(t)
	provider.Logs, provider.Cache = t.TempDir(), t.TempDir()
	provider.Sockets = folderstest.ShortAbsolute(t)
	provider.VMImage = writeLocalVMArchive(t, vmimagetest.VMFiles(runtime.GOARCH))
	provider.Assets = t.TempDir()

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	provider.Binary = self

	err = PrepareDisks(provider.Assets)
	if err != nil {
		t.Fatal(err)
	}

	intent := anIntent()
	intent.Image, intent.ImageDigest = launchImage(t, &provider)

	err = provider.Intend(intent)
	if err != nil {
		t.Fatal(err)
	}

	instance := onlyInstance(t, provider)

	err = provider.Received(instance, aReceipt(time.Time{}))
	if err != nil {
		t.Fatal(err)
	}

	err = provider.RunInstance(ctx, instance, 1, free)
	if err == nil || !strings.Contains(err.Error(), hypervisor.ErrNone.Error()) {
		t.Fatalf("the launch ended with %v; want the VM's start: %v", err, hypervisor.ErrNone)
	}
}
