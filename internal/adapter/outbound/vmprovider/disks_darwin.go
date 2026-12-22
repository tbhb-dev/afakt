// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

const (
	workspaceDisk = "workspace.ext4"
	diskSize      = 2 << 30
	// A file with this suffix marks a workspace disk that afakt made empty.
	newMark = ".new"
	// The longest path of a Unix socket on macOS, without its closing NUL.
	maxSocketPath = 103
	// A workload directory is named by this many characters of a hash.
	dirNameLength = 24
)

var errDamaged = errors.New("it holds data but no sound ext4 superblock. " +
	"afakt will not format it: move it aside to get an empty disk")

// firstBootScript runs as PID 1 ahead of the image's own init, and formats the
// workspace disk with the image's formatter. "guest blank" passes only for a
// disk of zeros, so a disk that contains anything is left for init to mount or
// refuse. The kernel command line allows no double quote in it.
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

// CheckControlPath reports a state folder too deep to hold a control socket.
func (p Provider) CheckControlPath() error {
	const separators = 2

	length := len(p.State) + dirNameLength + len("control") + separators
	if length > maxSocketPath {
		return fmt.Errorf("state folder %s is too deep: the control socket path "+
			"would be %d bytes and macOS allows %d: %w",
			p.State, length, maxSocketPath, os.ErrInvalid)
	}

	return nil
}

// PrepareDisks makes the disks that dir lacks, then refuses a damaged workspace
// disk. It never changes a disk that exists.
func PrepareDisks(dir string) error {
	err := createDisk(filepath.Join(dir, "scratch"), false)
	if err != nil {
		return err
	}

	path := filepath.Join(dir, workspaceDisk)

	err = createDisk(path, true)
	if err != nil {
		return err
	}

	return checkDisk(path)
}

// createDisk builds a sparse disk beside path and renames it into place, so the
// disk is never partly made. Of two callers at once, one rename wins.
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
	// After the rename there is nothing left here to remove.
	defer func() { _ = os.Remove(file.Name()) }()

	err = errors.Join(file.Truncate(diskSize), file.Close())
	if err != nil {
		return err
	}

	err = unix.RenamexNp(file.Name(), path, unix.RENAME_EXCL)
	if errors.Is(err, os.ErrExist) {
		return nil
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

	_, err = os.Stat(path + newMark)
	if err == nil {
		empty, err := blank(file)
		if err != nil || empty {
			return err
		}
	}

	if ext4(file) {
		return nil
	}

	return fmt.Errorf("workspace disk %s is damaged: %w", path, errDamaged)
}

// blank reports whether file reads as zeros. It skips the holes.
func blank(file *os.File) (bool, error) {
	start, err := unix.Seek(int(file.Fd()), 0, unix.SEEK_DATA)
	if errors.Is(err, unix.ENXIO) {
		return true, nil
	}

	if err == nil {
		_, err = file.Seek(start, io.SeekStart)
	}

	if err != nil {
		return false, errors.Join(err)
	}

	buf, zero := make([]byte, 1<<20), make([]byte, 1<<20)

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

// ext4 reports whether the superblock has the ext4 magic number and, on a file
// system that keeps one, a matching checksum.
func ext4(file io.ReaderAt) bool {
	const (
		offset, size      = 1024, 1024
		magicAt, magic    = 0x38, 0xEF53
		featuresAt, csums = 0x64, 0x400
		checksumAt        = 0x3FC
	)

	block := make([]byte, size)

	_, err := file.ReadAt(block, offset)
	if err != nil || binary.LittleEndian.Uint16(block[magicAt:]) != magic {
		return false
	}

	if binary.LittleEndian.Uint32(block[featuresAt:])&csums == 0 {
		return true
	}
	// ext4 stores a CRC-32C without the final inversion.
	sum := crc32.Checksum(block[:checksumAt], crc32.MakeTable(crc32.Castagnoli))

	return binary.LittleEndian.Uint32(block[checksumAt:]) == ^sum
}

// firstBoot returns the kernel arguments that format an empty workspace disk,
// for a disk marked new. They must end the command line.
func (plan boot) firstBoot() (string, error) {
	if plan.Spec.Workspace != nil {
		return "", nil
	}

	path, err := filepath.EvalSymlinks(filepath.Join(plan.Assets, workspaceDisk))
	if err != nil {
		return "", errors.Join(err)
	}

	_, err = os.Stat(path + newMark)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}

	if err != nil {
		return "", errors.Join(err)
	}

	return ` rdinit=/bin/busybox -- sh -c "` + firstBootScript + `"`, nil
}
