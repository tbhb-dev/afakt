// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmfiles_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/cow"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/vmfiles"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

const refused = windows.FILE_ATTRIBUTE_SPARSE_FILE | windows.FILE_ATTRIBUTE_COMPRESSED |
	windows.FILE_ATTRIBUTE_ENCRYPTED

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

func TestGiveRefusesSparseDisk(t *testing.T) {
	t.Parallel()

	own := t.TempDir()
	machine := standIns(t, t.TempDir(), own)
	sparse(t, machine.Disks[1].Path)

	_, err := vmfiles.FixedVHD.Give(machine, filepath.Join(own, "vm"))
	if !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("a sparse disk: %v", err)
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
