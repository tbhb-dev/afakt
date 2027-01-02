// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/cow"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

const (
	workspaceDisk = "workspace.ext4"
	homeDiskFile  = "home.ext4"
	diskSize      = workloads.MinDiskSize
	newMark       = ".new" // Marks a workspace or home disk that afakt made empty.
	maxSocketPath = 103    // The longest Unix socket path that every system takes.
	dirNameLength = 24     // The characters of a hash that name a workload directory.
)

var (
	errDamaged = errors.New("it holds data but no ext4 superblock. " +
		"afakt will not format it: move it aside to get an empty disk")
	errUsed = errors.New("it holds data: move it aside to get an empty disk")
)

// CheckControlPath reports a folder too deep to hold a control socket.
func (p Provider) CheckControlPath() error {
	length := len(filepath.Join(p.Sockets, strings.Repeat("x", dirNameLength), "control"))
	if length > maxSocketPath {
		return fmt.Errorf("socket folder %s is too deep: the control socket path "+
			"would be %d bytes and at most %d fit: %w",
			p.Sockets, length, maxSocketPath, os.ErrInvalid)
	}

	return nil
}

// PrepareDisks makes the disks that dir lacks, then refuses a damaged workspace
// or home disk. It never changes a disk that exists.
func PrepareDisks(dir string) error {
	workPath, homePath := filepath.Join(dir, workspaceDisk), filepath.Join(dir, homeDiskFile)

	err := errors.Join(
		createDisk(filepath.Join(dir, scratchDisk), false),
		createDisk(workPath, true),
		createDisk(homePath, true),
	)
	if err != nil {
		return err
	}

	return errors.Join(checkDisk(workPath), checkDisk(homePath))
}

// createDisk builds a sparse disk beside path and moves it into place, so the
// disk is never partly made. Of two callers at once, one wins.
func createDisk(path string, format bool) error {
	_, err := os.Lstat(path)
	if !errors.Is(err, os.ErrNotExist) {
		return errors.Join(err)
	}

	// The mark precedes the disk, so no empty disk is ever without it.
	if format {
		err = os.WriteFile(path+newMark, nil, privateFile)
		if err != nil {
			return errors.Join(err)
		}
	}

	file, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+"-*")
	if err != nil {
		return errors.Join(err)
	}
	defer func() { _ = os.Remove(file.Name()) }()

	err = files.MarkSparse(file)
	if err == nil {
		err = file.Truncate(diskSize)
	}

	err = errors.Join(err, file.Close())
	if err != nil {
		return err
	}

	err = atomicfile.Place(file.Name(), path)
	if errors.Is(err, os.ErrExist) {
		return nil
	}

	return errors.Join(err)
}

// statMark looks for the mark beside the disk.
func statMark(path string) error {
	_, err := os.Stat(path + newMark)

	return errors.Join(err)
}

// checkDisk accepts an empty disk that afakt made, or an ext4 file system.
func checkDisk(path string) error {
	//nolint:gosec // The disk lies in the operator's assets folder.
	file, err := os.Open(path)
	if err != nil {
		return errors.Join(err)
	}
	defer func() { _ = file.Close() }()

	if statMark(path) == nil {
		empty, err := cow.Blank(file)
		if err != nil || empty {
			return errors.Join(err)
		}
	}

	const (
		magicOffset = 1024 + 56
		ext4Magic   = 0xEF53
	)

	var magic [2]byte

	_, err = file.ReadAt(magic[:], magicOffset)
	if err != nil || binary.LittleEndian.Uint16(magic[:]) != ext4Magic {
		return fmt.Errorf("%s: %w", path, errDamaged)
	}

	return nil
}

func blankDisk(path string) (bool, error) {
	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		return false, errors.Join(err)
	}
	defer func() { _ = file.Close() }()

	empty, err := cow.Blank(file)

	return empty, errors.Join(err)
}

// growDisk sets a sparse disk copy's logical size without touching its data.
func growDisk(path string, size int64) error {
	if size == 0 {
		return nil
	}

	info, err := os.Stat(path)
	if err != nil {
		return errors.Join(err)
	}

	if size <= info.Size() {
		return nil
	}

	return errors.Join(os.Truncate(path, size))
}

// storage makes the disks of an instance. It returns them, the kernel's
// arguments for them, and what has to end the command line.
func (plan boot) storage(
	ctx context.Context, sizes workloads.DiskSizes,
) ([]workloads.Disk, string, string, error) {
	var (
		disks       []workloads.Disk
		diskArgs    strings.Builder
		formatDisks []string
	)

	for _, serial := range []string{baseDisk, scratchDisk, workDisk, homeDisk} {
		path, err := plan.clone(ctx, serial)
		if err != nil {
			return nil, "", "", err
		}

		// Before the disk grows: on Windows, reading it takes as long as it's large.
		var blank string

		if serial == scratchDisk {
			blank, err = scratchArgument(path)
			if err != nil {
				return nil, "", "", err
			}
		}

		format, err := plan.growCopy(serial, path, sizes)
		if err != nil {
			return nil, "", "", err
		}

		if format {
			formatDisks = append(formatDisks, serial)
		}

		info, err := os.Stat(path)
		if err != nil {
			return nil, "", "", errors.Join(err)
		}

		fmt.Fprintf(&diskArgs, " afakt.%s=%d%s", serial, info.Size(), blank)

		disks = append(
			disks, workloads.Disk{Name: serial, Path: path, ReadOnly: serial == baseDisk},
		)
	}

	// The cache's own file: no VM writes to it, so workloads share it where the
	// hypervisor takes raw files.
	disks = append(disks, workloads.Disk{Name: "image", Path: plan.Image.Disk, ReadOnly: true})

	return disks, diskArgs.String(), firstBootScript(formatDisks), nil
}

// growCopy grows a new disk to its size, and reports whether the first boot has
// to format it.
func (plan boot) growCopy(serial, path string, sizes workloads.DiskSizes) (bool, error) {
	switch serial {
	case scratchDisk:
		return false, growDisk(path, sizes.Scratch)
	case workDisk:
		return plan.growNewDisk(workspaceDisk, path, sizes.Workspace)
	case homeDisk:
		return plan.growNewDisk(homeDiskFile, path, sizes.Home)
	default:
		return false, nil
	}
}

func (plan boot) growNewDisk(template, path string, size int64) (bool, error) {
	format, err := plan.formatsDisk(template, path)
	if err != nil || !format {
		return false, err
	}

	return true, growDisk(path, size)
}

func templateName(serial string) string {
	switch serial {
	case workDisk:
		return workspaceDisk
	case homeDisk:
		return homeDiskFile
	default:
		return serial
	}
}

// clone returns the file of an instance's disk. The base disk is the one in the
// assets. A workload keeps its workspace and home disks for its next instance,
// and each instance starts with an empty scratch disk.
func (plan boot) clone(ctx context.Context, serial string) (string, error) {
	if serial == baseDisk {
		return filepath.Join(plan.Assets, serial), nil
	}

	name, dest := templateName(serial), plan.files.DiskName(serial)

	if serial == workDisk || serial == homeDisk {
		// A VM that ended with its supervisor left the disk as its VM had it.
		err := plan.files.Cut(dest)
		if err == nil {
			_, err = os.Stat(dest)
		}

		if !errors.Is(err, os.ErrNotExist) {
			return dest, errors.Join(err)
		}
	}

	// A disk gets its name only once it's whole.
	partial := dest + ".partial"

	err := os.Remove(partial)
	if err == nil || errors.Is(err, os.ErrNotExist) {
		err = cow.Clone(ctx, filepath.Join(plan.Templates, name), partial)
	}

	if err == nil {
		err = os.Rename(partial, dest)
	}

	if err != nil {
		return "", fmt.Errorf("clone %s: %w", serial, err)
	}

	return dest, nil
}
