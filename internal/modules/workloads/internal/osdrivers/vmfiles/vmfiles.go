// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package vmfiles gets the files of a VM into the shape that this system's
// hypervisor takes.
package vmfiles

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

const (
	private    = 0o600
	privateDir = 0o700
)

// Shape is what a hypervisor takes of a VM's files. [Host] has this system's.
type Shape string

const (
	// Raw takes the files as afakt makes them, and VMs share those that no VM
	// writes to.
	Raw Shape = ""
	// FixedVHD gives each VM files that no other VM gets, the kernel too, because
	// HCS lets the VM's account change them. Each disk is a fixed VHD, and Windows
	// attaches none that is sparse, compressed or encrypted.
	FixedVHD Shape = ".vhd"
)

// DiskName is the name of the file of a writable disk.
func (s Shape) DiskName(name string) string { return name + string(s) }

// Give returns machine with the files that its hypervisor takes. The initramfs
// and the writable disks must be the workload's own already: each disk gets its
// footer where it is. Copies of the other files go into the folder dir, which
// Give replaces, and which goes once the VM is gone.
func (s Shape) Give(machine workloads.Machine, dir string) (workloads.Machine, error) {
	if s == Raw {
		return machine, nil
	}

	// A boot that a crash ended may have left copies.
	err := errors.Join(os.RemoveAll(dir), os.MkdirAll(dir, privateDir))
	if err == nil {
		kernel := filepath.Join(dir, "kernel")
		err = copyWhole(machine.Kernel, kernel)
		machine.Kernel = kernel
	}

	machine.Disks = slices.Clone(machine.Disks)
	files := []string{machine.Kernel, machine.Initrd}

	for i := range machine.Disks {
		disk := &machine.Disks[i]
		if err == nil {
			err = s.prepareDisk(disk, dir)
		}

		files = append(files, disk.Path)
	}

	for _, file := range files {
		if err == nil {
			err = check(file)
		}
	}

	if err != nil {
		return machine, fmt.Errorf("make the VM's files: %w", err)
	}

	return machine, nil
}

// Cut makes the disk at path raw again. Call it once the VM is gone, and before
// reading the disk, for one that the workload keeps. A disk that's raw or isn't
// there stays as it is.
func (s Shape) Cut(path string) error {
	if s == Raw {
		return nil
	}

	return cut(path)
}

// Release marks the raw disk at path sparse and releases its zero ranges, so an
// ended workload's kept disk takes only about what was written to it. Call it
// once the VM is gone, after [Shape.Cut]. It fails while anything has the file
// open for writing, and stops when ctx ends. On systems that keep raw disks, or if
// the file isn't there, it does nothing.
func (s Shape) Release(ctx context.Context, path string) error {
	if s == Raw {
		return nil
	}

	return release(ctx, path)
}

// Discard removes the disk at path, which one instance had to itself. Where the
// files are raw, it stays.
func (s Shape) Discard(path string) error {
	if s == Raw {
		return nil
	}

	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	return errors.Join(err)
}

func (s Shape) prepareDisk(disk *workloads.Disk, dir string) error {
	var err error

	if disk.ReadOnly {
		own := filepath.Join(dir, s.DiskName(disk.Name))
		err = copyWhole(disk.Path, own)
		disk.Path = own
	} else {
		err = materialize(disk.Path)
	}

	if err != nil {
		return err
	}

	return addFooter(disk.Path)
}

// copyWhole writes every byte of source to the new file dest, so that dest has
// no holes, whatever source has.
func copyWhole(source, dest string) error {
	from, err := os.Open(filepath.Clean(source))
	if err != nil {
		return errors.Join(err)
	}

	defer func() { _ = from.Close() }()

	target, err := os.OpenFile(filepath.Clean(dest), os.O_CREATE|os.O_EXCL|os.O_WRONLY, private)
	if err != nil {
		return errors.Join(err)
	}

	_, err = io.Copy(target, from)

	return errors.Join(err, target.Close())
}
