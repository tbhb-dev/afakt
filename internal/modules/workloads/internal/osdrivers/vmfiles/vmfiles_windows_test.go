// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmfiles_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/cow"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/vmfiles"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

const (
	refused = windows.FILE_ATTRIBUTE_SPARSE_FILE | windows.FILE_ATTRIBUTE_COMPRESSED |
		windows.FILE_ATTRIBUTE_ENCRYPTED
	largeDiskSize = 16 << 20
)

// The linter has to know that Errno is an error.
var _ error = syscall.Errno(0)

func attributes(t *testing.T, path string) uint32 {
	t.Helper()

	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}

	found, err := windows.GetFileAttributes(name)
	if err != nil {
		t.Fatal(err)
	}

	return found
}

func allocated(t *testing.T, path string) int64 {
	t.Helper()

	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = file.Close() }()

	// Windows FILE_STANDARD_INFO is 24 bytes; AllocationSize is the leading int64.
	buf := make([]byte, 24)

	err = windows.GetFileInformationByHandleEx(windows.Handle(file.Fd()),
		windows.FileStandardInfo, &buf[0], uint32(len(buf)))
	if err != nil {
		t.Fatal(err)
	}

	var alloc int64

	_, err = binary.Decode(buf[:8], binary.LittleEndian, &alloc)
	if err != nil {
		t.Fatal(err)
	}

	return alloc
}

// sparse makes a sparse file of diskSize bytes with data in its middle.
func sparse(t *testing.T, path string) []byte {
	t.Helper()

	file, err := os.OpenFile(filepath.Clean(path), os.O_CREATE|os.O_TRUNC|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	err = errors.Join(files.MarkSparse(file), file.Truncate(diskSize))

	_, writeErr := file.WriteAt([]byte("data"), diskSize/2)

	err = errors.Join(err, writeErr, file.Close())
	if err != nil || attributes(t, path)&windows.FILE_ATTRIBUTE_SPARSE_FILE == 0 {
		t.Fatalf("no sparse file: %v", err)
	}

	want := make([]byte, diskSize)
	copy(want[diskSize/2:], "data")

	return want
}

func TestHost(t *testing.T) {
	t.Parallel()

	if shape := vmfiles.Host(); shape != vmfiles.FixedVHD {
		t.Fatalf("Host() = %q; want fixed VHDs", shape)
	}
}

// Safety: no file for HCS is sparse, also when its source is, and the copy of a
// sparse file that was just written has all of its data (tbhb-dev/afakt#2348).
func TestNoFileForHCSIsSparse(t *testing.T) {
	t.Parallel()

	shared, own := t.TempDir(), t.TempDir()
	machine := standIns(t, shared, own)

	base := sparse(t, machine.Disks[0].Path)
	template := filepath.Join(shared, "workspace.ext4")
	work := sparse(t, template)

	// A writable disk is a copy of a template, which then grows.
	machine.Disks[1].Path = filepath.Join(own, "grown.vhd")
	err := cow.Clone(t.Context(), template, machine.Disks[1].Path)

	err = errors.Join(err, os.Truncate(machine.Disks[1].Path, 2*diskSize))
	if err != nil {
		t.Fatal(err)
	}

	given, err := vmfiles.FixedVHD.Give(machine, filepath.Join(own, "vm"))
	if err != nil {
		t.Fatal(err)
	}

	for _, path := range paths(given) {
		if found := attributes(t, path); found&refused != 0 {
			t.Errorf("%s has the attributes %#x", path, found)
		}
	}

	if !bytes.Equal(read(t, given.Disks[0].Path)[:diskSize], base) ||
		!bytes.Equal(read(t, given.Disks[1].Path)[:diskSize], work) {
		t.Error("a copy lost data")
	}
}

func TestGiveSparseFiles(t *testing.T) {
	t.Parallel()

	own := t.TempDir()
	machine := standIns(t, t.TempDir(), own)
	want := sparse(t, machine.Disks[1].Path)

	given, err := vmfiles.FixedVHD.Give(machine, filepath.Join(own, "vm"))
	got := read(t, given.Disks[1].Path)
	checkFooter(t, got)

	if err != nil || attributes(t, given.Disks[1].Path)&refused != 0 ||
		!bytes.Equal(got[:diskSize], want) {
		t.Fatalf("a sparse kept disk: %v", err)
	}

	sparse(t, machine.Initrd)

	_, err = vmfiles.FixedVHD.Give(machine, filepath.Join(own, "vm"))
	if !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("a sparse initrd: %v", err)
	}
}

func TestGiveRefusesCompressedDisk(t *testing.T) {
	t.Parallel()

	own := t.TempDir()
	machine := standIns(t, t.TempDir(), own)

	file, err := os.OpenFile(filepath.Clean(machine.Disks[1].Path), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}

	format := []byte{1, 0} // COMPRESSION_FORMAT_DEFAULT, as a little-endian word.

	var size uint32

	err = windows.DeviceIoControl(windows.Handle(file.Fd()), windows.FSCTL_SET_COMPRESSION,
		&format[0], uint32(len(format)), nil, 0, &size, nil)

	closeErr := file.Close()
	if err != nil {
		t.Skip("the file system of the temporary folder doesn't compress:", err)
	}

	_, err = vmfiles.FixedVHD.Give(machine, filepath.Join(own, "vm"))
	if closeErr != nil || !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("a compressed disk: %v, %v", closeErr, err)
	}
}

// Properties 1, 2, 3: Release refuses a disk with a footer, shrinks a raw disk to
// about what was written while keeping every byte identical, and Give makes it
// ordinary again for the next boot.
func TestReleaseShrinksAndRestoresDisk(t *testing.T) {
	t.Parallel()

	own := t.TempDir()
	machine := standIns(t, t.TempDir(), own)
	want := make([]byte, largeDiskSize)
	copy(want[0:], "superblock")
	copy(want[largeDiskSize/2:], "workspace file")
	copy(want[largeDiskSize-512:], "conectix")

	work := write(t, machine.Disks[1].Path, want)

	_, err := vmfiles.FixedVHD.Give(machine, filepath.Join(own, "vm"))
	if err != nil {
		t.Fatal(err)
	}

	err = vmfiles.FixedVHD.Release(t.Context(), work)
	if !errors.Is(err, os.ErrInvalid) ||
		attributes(t, work)&windows.FILE_ATTRIBUTE_SPARSE_FILE != 0 {
		t.Fatalf("Release with footer = %v", err)
	}

	err = vmfiles.FixedVHD.Cut(work)
	writer, openErr := os.OpenFile(filepath.Clean(work), os.O_RDWR, 0)

	held := vmfiles.FixedVHD.Release(t.Context(), work)
	if !errors.Is(held, windows.ERROR_SHARING_VIOLATION) ||
		attributes(t, work)&windows.FILE_ATTRIBUTE_SPARSE_FILE != 0 {
		t.Fatalf("Release of a disk open for writing = %v", held)
	}

	err = errors.Join(
		err, openErr, writer.Close(),
		vmfiles.FixedVHD.Release(t.Context(), work), vmfiles.FixedVHD.Release(t.Context(), work),
	)
	if err != nil || attributes(t, work)&windows.FILE_ATTRIBUTE_SPARSE_FILE == 0 ||
		allocated(t, work) > 2<<20 || !bytes.Equal(read(t, work), want) {
		t.Fatalf("released disk: err=%v alloc=%d", err, allocated(t, work))
	}

	given, err := vmfiles.FixedVHD.Give(machine, filepath.Join(own, "vm"))
	got := read(t, given.Disks[1].Path)

	if err != nil || attributes(t, given.Disks[1].Path)&refused != 0 ||
		len(got) != largeDiskSize+512 || !bytes.Equal(got[:largeDiskSize], want) {
		t.Fatalf("rebooted disk: err=%v len=%d", err, len(got))
	}
}

// V1 and Property 4: a series of finished disks keeps space proportional to what
// was written, and a failing Release leaves the disk intact and readable.
func TestReleaseSeriesAndFailure(t *testing.T) {
	t.Parallel()

	dir, totalAlloc := t.TempDir(), int64(0)
	for idx := range 5 {
		want := make([]byte, largeDiskSize)
		copy(want[1<<20:], fmt.Sprintf("run-%d-output", idx))
		path := write(t, filepath.Join(dir, fmt.Sprintf("work-%d.vhd", idx)), want)

		err := vmfiles.FixedVHD.Release(t.Context(), path)
		if err != nil || !bytes.Equal(read(t, path), want) {
			t.Fatalf("run %d: %v", idx, err)
		}

		totalAlloc += allocated(t, path)
	}

	if totalAlloc >= largeDiskSize {
		t.Fatalf("5 released disks kept %d bytes, want < %d", totalAlloc, largeDiskSize)
	}

	want := make([]byte, diskSize)
	copy(want[diskSize/2:], "kept data")
	ro := write(t, filepath.Join(dir, "ro.vhd"), want)

	t.Cleanup(func() { _ = os.Chmod(ro, 0o600) })

	err := os.Chmod(ro, 0o400)
	if err != nil {
		t.Fatal(err)
	}

	err = vmfiles.FixedVHD.Release(t.Context(), ro)
	if err == nil || !bytes.Equal(read(t, ro), want) {
		t.Fatalf("read-only Release: %v", err)
	}
}
