// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/bootfiles"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
)

// bootMachine is the machine to boot, with the boot files of this boot's guest, in
// the files that the hypervisor takes. The caller ends with [discardBootInitrd].
func (plan boot) bootMachine(
	ctx context.Context, access handover.Access,
) (workloads.Machine, error) {
	spec, err := plan.machine(ctx)
	if err != nil {
		return spec, err
	}

	err = addBootFiles(&spec, access, plan.Spec.Labels[idLabel])
	if err != nil {
		return spec, err
	}

	spec, err = plan.files.Give(spec, filepath.Join(bootDir, vmDir))

	return spec, errors.Join(err)
}

// machine makes the workload's disks and describes the VM to boot.
func (plan boot) machine(ctx context.Context) (workloads.Machine, error) {
	var none workloads.Machine

	resources := plan.Spec.Resources

	disks, diskArgs, first, err := plan.storage(
		ctx, resources.Disks.Scratch, resources.Disks.Workspace,
	)
	if err != nil {
		return none, err
	}

	// The guest loads no pack of kernel modules. The script comes last.
	args := "panic=1" + diskArgs + " afakt.packs=none" + first

	if resources.VCPUs == 0 {
		resources.VCPUs = 4
	}

	if resources.MemoryBytes == 0 {
		resources.MemoryBytes = defaultMemory
	}

	return workloads.Machine{
		Kernel:      filepath.Join(plan.Assets, "kernel"),
		Initrd:      filepath.Join(plan.Assets, "initrd"),
		CommandLine: args,
		VCPUs:       resources.VCPUs,
		MemoryBytes: resources.MemoryBytes,
		Disks:       disks,
		GuestPort:   controlPort,
	}, nil
}

// addBootFiles gives the machine an initramfs with what the guest of the workload
// with this ID needs to know its host: the authorities that access has, and the ID.
func addBootFiles(spec *workloads.Machine, access handover.Access, workloadID string) error {
	files, err := bootfiles.New(access.TrustDomain, access.TrustBundle, workloadID)
	if err != nil {
		return errors.Join(err)
	}

	// An offline workload has no folder yet.
	target := filepath.Join(bootDir, bootInitrd)

	err = os.MkdirAll(bootDir, privateDir)
	if err == nil {
		err = errors.Join(files.WriteInitrd(spec.Initrd, target))
	}

	spec.Initrd = target

	return errors.Join(err)
}

// discardBootInitrd empties and deletes the initramfs with this boot's files, which nothing needs after the sign-in.
func discardBootInitrd() {
	err := bootfiles.DiscardInitrd(filepath.Join(bootDir, bootInitrd))
	// ast-grep-ignore: fault-handling-002 -- The file has no secret, and later cleanup tries again.
	if err != nil {
		slog.Warn("the boot's initramfs wasn't deleted", "reason", err)
	}
}
