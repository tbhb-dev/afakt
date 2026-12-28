// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/files/host"
	"go.tbhb.dev/afakt/internal/support/atomicfile"
	"go.tbhb.dev/afakt/internal/support/cow"
)

const (
	workspaceDisk = "workspace.ext4"
	diskSize      = workload.MinDiskSize
	newMark       = ".new" // Marks a workspace disk that afakt made empty.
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
// disk. It never changes a disk that exists.
func PrepareDisks(dir string) error {
	path := filepath.Join(dir, workspaceDisk)

	err := errors.Join(createDisk(filepath.Join(dir, scratchDisk), false), createDisk(path, true))
	if err != nil {
		return err
	}

	return checkDisk(path)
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

	err = host.New().MarkSparse(file)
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

	const magicAt, magic = 1024 + 0x38, 0xEF53

	var field [2]byte

	_, err = file.ReadAt(field[:], magicAt)
	if err == nil && binary.LittleEndian.Uint16(field[:]) == magic {
		return nil
	}

	return fmt.Errorf("workspace disk %s is damaged: %w", path, errDamaged)
}

// blankDisk reports whether the disk at path reads as zeros.
func blankDisk(path string) (bool, error) {
	//nolint:gosec // A disk in the operator's assets or the workload's own folder.
	file, err := os.Open(path)
	if err != nil {
		return false, errors.Join(err)
	}
	defer func() { _ = file.Close() }()

	empty, err := cow.Blank(file)

	return empty, errors.Join(err)
}

// growDisk enlarges a sparse disk file to size bytes if it is smaller. It
// never shrinks a disk.
func growDisk(path string, size int64) error {
	if size < workload.MinDiskSize || size > workload.MaxDiskSize {
		return fmt.Errorf("disk size %d bytes must be from 2 GiB to 1 TiB: %w", size, os.ErrInvalid)
	}

	info, err := os.Stat(path)
	if err != nil {
		return errors.Join(err)
	}

	if info.Size() >= size {
		return nil
	}

	return errors.Join(os.Truncate(path, size))
}
