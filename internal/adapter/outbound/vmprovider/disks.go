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

	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/files"
)

const (
	workspaceDisk = "workspace.ext4"
	diskSize      = 2 << 30
	newMark       = ".new" // Marks a workspace disk that afakt made empty.
	maxSocketPath = 103    // The longest Unix socket path that every system takes.
	dirNameLength = 24     // The characters of a hash that name a workload directory.
	scanSize      = 1 << 20
)

var errScratch = errors.New("it holds data, and the guest would format it")

var errDamaged = errors.New("it holds data but no ext4 superblock. " +
	"afakt will not format it: move it aside to get an empty disk")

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

	err = errors.Join(file.Truncate(diskSize), file.Close())
	if err != nil {
		return err
	}

	err = files.Place(file.Name(), path)
	if errors.Is(err, os.ErrExist) {
		return nil
	}

	return errors.Join(err)
}

// firstBootScript runs as PID 1 before the image's init and formats the
// workspace disk only if "guest blank" finds all zeros. The kernel command line
// allows no double quote in it.
const firstBootScript = `set -eu; b=/bin/busybox
$b mount -t devtmpfs dev /dev; $b mount -t sysfs sys /sys; $b sleep 0.2
disk() { d=$($b grep -lx afakt-$1 /sys/block/*/serial); d=${d%/serial}; echo /dev/${d##*/}; }
work=$(disk work)
if /guest blank $work; then
$b mount -t erofs -o ro $(disk base) /base
LD_LIBRARY_PATH=/base/lib:/base/usr/lib /base/sbin/mkfs.ext4 -q $work
$b umount /base
fi
$b umount /sys; $b umount /dev
exec /init`

// firstBoot ends args with the script that formats a local workload's disk, if
// it is marked new. Nothing may follow it.
func (plan boot) firstBoot(args string) (string, error) {
	if plan.Managed || plan.Spec.Workspace != nil {
		return args, nil
	}

	err := statMark(filepath.Join(plan.Assets, workspaceDisk))
	if errors.Is(err, os.ErrNotExist) {
		return args, nil
	}

	return args + ` rdinit=/bin/busybox -- sh -c "` + firstBootScript + `"`, err
}

// statMark looks for the mark beside a linked disk's real place.
func statMark(path string) error {
	target, err := filepath.EvalSymlinks(path)
	if err == nil {
		_, err = os.Stat(target + newMark)
	}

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
	file, err := os.Open(path) //nolint:gosec // The workload's own disk.
	if err != nil {
		return "", errors.Join(err)
	}
	defer func() { _ = file.Close() }()

	empty, err := blank(file)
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

// blank reports whether file reads as zeros. It skips the holes.
func blank(file *os.File) (bool, error) {
	// This also moves the offset that Read starts from.
	_, err := files.NextData(file, 0)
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
