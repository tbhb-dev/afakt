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
)

// signedMachine is the machine to boot, with the certificates of this boot, in
// the files that the hypervisor takes. The caller ends with [discardSigned].
func (plan boot) signedMachine(
	ctx context.Context,
) (workloads.Machine, bootfiles.Identity, error) {
	var none bootfiles.Identity

	spec, err := plan.machine(ctx)
	if err != nil {
		return spec, none, err
	}

	identity, err := sign(&spec, plan.Spec.Labels[idLabel])
	if err != nil {
		return spec, none, err
	}

	spec, err = plan.files.Give(spec, filepath.Join(bootDir, vmDir))
	if err != nil {
		return spec, none, errors.Join(err)
	}

	return spec, identity, nil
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

// sign gives the machine an initramfs with new certificates for this boot of the
// workload with this ID, and returns the host's identity for them.
func sign(spec *workloads.Machine, workloadID string) (bootfiles.Identity, error) {
	identity, files, err := bootfiles.New(workloadID)
	if err != nil {
		return bootfiles.Identity{}, errors.Join(err)
	}

	// An offline workload has no folder yet.
	target := filepath.Join(bootDir, signedInitrd)

	err = os.MkdirAll(bootDir, privateDir)
	if err == nil {
		err = errors.Join(files.WriteInitrd(spec.Initrd, target))
	}

	spec.Initrd = target

	return identity, errors.Join(err)
}

// discardSigned empties and deletes the initramfs with this boot's files, which nothing needs after the sign-in.
func discardSigned() {
	err := bootfiles.DiscardInitrd(filepath.Join(bootDir, signedInitrd))
	// ast-grep-ignore: fault-handling-002 -- The file has no secret, and later cleanup tries again.
	if err != nil {
		slog.Warn("the boot's initramfs wasn't deleted", "reason", err)
	}
}
