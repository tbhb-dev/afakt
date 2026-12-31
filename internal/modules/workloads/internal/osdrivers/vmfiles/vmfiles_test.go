// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmfiles_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/vmfiles"
)

const diskSize = 1 << 20

func write(t *testing.T, path string, data []byte) string {
	t.Helper()

	err := os.WriteFile(path, data, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	return path
}

func read(t *testing.T, path string) []byte {
	t.Helper()

	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil || data == nil {
		t.Fatal(err)

		return []byte{} // nilaway doesn't know that Fatal stops.
	}

	return data
}

// standIns are the files of a machine: those in shared are every workload's, and
// those in own are one workload's.
func standIns(t *testing.T, shared, own string) workloads.Machine {
	t.Helper()

	var machine workloads.Machine

	machine.Kernel = write(t, filepath.Join(shared, "kernel"), []byte("kernel"))
	machine.Initrd = write(t, filepath.Join(own, "initrd"), []byte("initrd with a key"))
	machine.Disks = []workloads.Disk{
		{Name: "base", Path: write(t, filepath.Join(shared, "base"), disk('b')), ReadOnly: true},
		{Name: "work", Path: write(t, filepath.Join(own, "work.vhd"), disk('w')), ReadOnly: false},
	}

	return machine
}

func disk(fill byte) []byte { return bytes.Repeat([]byte{fill}, diskSize) }

func paths(machine workloads.Machine) []string {
	all := make([]string, 0, len(machine.Disks)+2)
	all = append(all, machine.Kernel, machine.Initrd)

	for _, disk := range machine.Disks {
		all = append(all, disk.Path)
	}

	return all
}

// checkFooter reads the fields of a fixed disk's footer.
func checkFooter(t *testing.T, data []byte) {
	t.Helper()

	order := binary.BigEndian
	sector := data[len(data)-512:]

	//nolint:gosec // A footed disk is longer than its footer.
	size := uint64(len(data) - 512)
	if string(sector[:8]) != "conectix" || order.Uint64(sector[48:]) != size ||
		order.Uint32(sector[60:]) != 2 {
		t.Errorf("footer = %x", sector[:84])
	}

	// The checksum is the complement of the sum of all other bytes.
	sum := uint32(0)

	for i, value := range sector {
		if i < 64 || i >= 68 {
			sum += uint32(value)
		}
	}

	if order.Uint32(sector[64:]) != ^sum {
		t.Errorf("checksum = %x, want %x", order.Uint32(sector[64:]), ^sum)
	}
}

// Safety: two workloads never get the same file, and a copy has every byte of
// its source, also one that was just written. The initramfs, which has a key,
// isn't copied, and a writable disk stays where its workload keeps it.
func TestGive(t *testing.T) {
	t.Parallel()

	shared := t.TempDir()
	first, second := give(t, shared), give(t, shared)

	for _, path := range paths(first) {
		if slices.Contains(paths(second), path) || filepath.Dir(path) == shared {
			t.Errorf("another VM gets %s", path)
		}
	}

	if len(read(t, filepath.Join(shared, "base"))) != diskSize {
		t.Error("the shared disk changed")
	}
}

// give makes the files of one workload's VM, and checks them.
func give(t *testing.T, shared string) workloads.Machine {
	t.Helper()

	own := t.TempDir()
	machine := standIns(t, shared, own)

	given, err := vmfiles.FixedVHD.Give(machine, filepath.Join(own, "vm"))
	if err != nil {
		t.Fatal(err)
	}

	base, work := read(t, given.Disks[0].Path), read(t, given.Disks[1].Path)
	checkFooter(t, base)
	checkFooter(t, work)

	if !bytes.Equal(read(t, given.Kernel), []byte("kernel")) ||
		!bytes.Equal(base[:diskSize], disk('b')) || !bytes.Equal(work[:diskSize], disk('w')) {
		t.Error("a file lost data")
	}

	if given.Initrd != machine.Initrd || given.Disks[1].Path != machine.Disks[1].Path ||
		filepath.Base(given.Disks[0].Path) != "base.vhd" ||
		machine.Disks[0].Path != filepath.Join(shared, "base") {
		t.Errorf("given %+v from %+v", given, machine)
	}

	return given
}

// A second boot replaces the copies that a crash left, and the footer of the
// disk that the workload keeps.
func TestGiveAgain(t *testing.T) {
	t.Parallel()

	own := t.TempDir()
	machine := standIns(t, t.TempDir(), own)

	for range 2 {
		given, err := vmfiles.FixedVHD.Give(machine, filepath.Join(own, "vm"))
		if err != nil {
			t.Fatal(err)
		}

		if work := read(t, given.Disks[1].Path); len(work) != diskSize+512 {
			t.Fatalf("the kept disk has %d bytes", len(work))
		}
	}
}

// Safety: a guest writes its disk's last sector. A footer that it put there is
// data: the VM gets afakt's own after it, and no cut takes the data.
func TestGuestsFooterIsData(t *testing.T) {
	t.Parallel()

	own := t.TempDir()
	machine := standIns(t, t.TempDir(), own)

	forged := disk('w')
	copy(forged[diskSize-512:], "conectix")
	binary.BigEndian.PutUint64(forged[diskSize-512+48:], diskSize-512)
	binary.BigEndian.PutUint32(forged[diskSize-512+60:], 4) // A differencing disk.
	work := write(t, machine.Disks[1].Path, forged)

	err := vmfiles.FixedVHD.Cut(work)
	if err != nil || !bytes.Equal(read(t, work), forged) {
		t.Fatalf("a cut of a raw disk took data: %v", err)
	}

	_, err = vmfiles.FixedVHD.Give(machine, filepath.Join(own, "vm"))
	if err != nil {
		t.Fatal(err)
	}

	given := read(t, work)
	checkFooter(t, given)

	err = vmfiles.FixedVHD.Cut(work)
	if err == nil {
		err = vmfiles.FixedVHD.Cut(work)
	}

	if err != nil || !bytes.Equal(given[:diskSize], forged) || !bytes.Equal(read(t, work), forged) {
		t.Fatalf("the disk lost data: %v", err)
	}
}

func TestGiveRefuses(t *testing.T) {
	t.Parallel()

	for _, size := range []int{0, 100, 4096 + 1, 1024} {
		own := t.TempDir()
		machine := standIns(t, t.TempDir(), own)
		work := write(t, machine.Disks[1].Path, make([]byte, size))

		_, err := vmfiles.FixedVHD.Give(machine, filepath.Join(own, "vm"))
		if !errors.Is(err, os.ErrInvalid) || len(read(t, work)) != size {
			t.Errorf("%d bytes: %v", size, err)
		}
	}

	own := t.TempDir()
	machine := standIns(t, t.TempDir(), own)
	machine.Kernel += "-absent"

	_, err := vmfiles.FixedVHD.Give(machine, filepath.Join(own, "vm"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a kernel that isn't there: %v", err)
	}
}

func TestRawStays(t *testing.T) {
	t.Parallel()

	own := t.TempDir()
	machine := standIns(t, t.TempDir(), own)
	footed := write(t, filepath.Join(own, "footed"), make([]byte, 4096+512))

	given, err := vmfiles.Raw.Give(machine, filepath.Join(own, "vm"))
	err = errors.Join(err, vmfiles.Raw.Cut(footed), vmfiles.Raw.Discard(footed))

	if err != nil || !slices.Equal(paths(given), paths(machine)) ||
		len(read(t, footed)) != 4096+512 || vmfiles.Raw.DiskName("work") != "work" {
		t.Fatalf("raw files changed: %+v, %v", given, err)
	}
}

func TestDiscard(t *testing.T) {
	t.Parallel()

	path := write(t, filepath.Join(t.TempDir(), "scratch.vhd"), disk('s'))
	err := errors.Join(
		vmfiles.FixedVHD.Discard(path), vmfiles.FixedVHD.Discard(path),
		vmfiles.FixedVHD.Cut(path),
	)
	_, statErr := os.Stat(path)

	if err != nil || !errors.Is(statErr, os.ErrNotExist) ||
		vmfiles.FixedVHD.DiskName("scratch") != "scratch.vhd" {
		t.Fatalf("the disk stayed: %v, %v", err, statErr)
	}
}
