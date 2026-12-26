// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/files/host"
)

const (
	workspaceDisk = "workspace.ext4"
	diskSize      = 2 << 30
	workspaceSize = 32 << 30
	scratchSize   = 64 << 30
	newMark       = ".new" // Marks a workspace disk that afakt made empty.
	maxSocketPath = 103    // The longest Unix socket path that every system takes.
	dirNameLength = 24     // The characters of a hash that name a workload directory.
	scanSize      = 1 << 20
)

var (
	errDamaged = errors.New("it holds data but no ext4 superblock. " +
		"afakt will not format it: move it aside to get an empty disk")
	errScratch = errors.New("it holds data, and the guest would format it")
	errUsed    = errors.New("it holds data: move it aside to get an empty disk")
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

	err = place(file.Name(), path)
	if errors.Is(err, os.ErrExist) {
		return nil
	}

	return errors.Join(err)
}

// place moves the file at from to the unused name to, on the same file system. It
// returns [os.ErrExist] and keeps both files when to is taken.
func place(from, to string) error {
	err := os.Link(from, to) // Unlike a rename, a link never replaces.
	if err == nil {
		err = os.Remove(from)
	}

	if err != nil {
		return fmt.Errorf("place: %w", err)
	}

	return nil
}

// formatsWork reports whether the first boot formats disk, a local workload's
// own copy of the workspace disk.
func (plan boot) formatsWork(disk string) (bool, error) {
	if plan.Managed || plan.Spec.Workspace != nil {
		return false, nil
	}

	err := statMark(filepath.Join(plan.Templates, workspaceDisk))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	return blankDisk(disk)
}

// firstBoot ends args with the script that formats disk, a local workload's own
// copy of the workspace disk, if that is marked new and the copy is blank.
// Nothing may follow it.
func (plan boot) firstBoot(args, disk string) (string, error) {
	format, err := plan.formatsWork(disk)
	if err != nil || !format {
		return args, err
	}

	return args + supervisor.FirstBoot, nil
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
		empty, err := blank(file)
		if err != nil || empty {
			return err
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

// scratchArgument lets the guest format the scratch disk at path without reading
// all of it first. It refuses a disk with data anywhere on it.
func scratchArgument(path string) (string, error) {
	empty, err := blankDisk(path)
	if err == nil && !empty {
		err = fmt.Errorf("scratch disk %s: %w", path, errScratch)
	}

	if err != nil {
		return "", err
	}

	return " afakt.scratch.blank=1", nil
}

// packArgument names the packs of kernel modules that the workload needs. The
// guest loads no other pack, and none later. It needs fuse itself.
func packArgument(resources workload.Resources) string {
	argument := " afakt.packs=fuse"
	if resources.Docker {
		argument += ",docker"
	}

	return argument
}

// blankDisk reports whether the disk at path reads as zeros.
func blankDisk(path string) (bool, error) {
	//nolint:gosec // A disk in the operator's assets or the workload's own folder.
	file, err := os.Open(path)
	if err != nil {
		return false, errors.Join(err)
	}
	defer func() { _ = file.Close() }()

	return blank(file)
}

// blank reports whether file reads as zeros. It skips the holes.
func blank(file *os.File) (bool, error) {
	// This also moves the offset that Read starts from.
	_, err := host.New().NextData(file, 0)
	if errors.Is(err, io.EOF) {
		return true, nil
	}

	if err != nil {
		return false, errors.Join(err)
	}

	buf, zero := make([]byte, scanSize), make([]byte, scanSize)

	for {
		count, err := file.Read(buf)
		if !bytes.Equal(buf[:count], zero[:count]) {
			return false, nil
		}

		if errors.Is(err, io.EOF) {
			return true, nil
		}

		if err != nil {
			return false, errors.Join(err)
		}
	}
}
