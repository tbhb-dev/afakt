// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hcs //nolint:testpackage // These have no public names.

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	diskSize = 1 << 20
	base     = "base"
)

// withFooter makes a raw disk of size bytes, adds its footer, and reads it back.
func withFooter(t *testing.T, size int) (string, []byte, error) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "disk.vhd")

	err := os.WriteFile(path, make([]byte, size), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	added := addFooter(path)

	return path, read(t, path), added
}

// checkFooter reads the fields of a fixed disk's footer.
func checkFooter(t *testing.T, sector []byte) {
	t.Helper()

	order := binary.BigEndian

	if string(sector[:8]) != "conectix" || order.Uint64(sector[48:]) != diskSize ||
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

func TestAddFooter(t *testing.T) {
	t.Parallel()

	path, data, err := withFooter(t, diskSize)
	if err != nil || data == nil || len(data) != diskSize+512 {
		t.Fatalf("the disk has %d bytes: %v", len(data), err)

		return // nilaway doesn't know that Fatalf stops.
	}

	sector := data[diskSize:]
	checkFooter(t, sector)

	err = addFooter(path)
	if err != nil || !bytes.Equal(read(t, path), data) {
		t.Errorf("a second footer changed the disk: %v", err)
	}
}

func TestAddFooterRefuses(t *testing.T) {
	t.Parallel()

	for _, size := range []int{0, 100, diskSize + 1} {
		_, data, err := withFooter(t, size)
		if !errors.Is(err, os.ErrInvalid) || len(data) != size {
			t.Errorf("%d bytes: now %d, %v", size, len(data), err)
		}
	}
}

func TestCheckDisks(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]error{
		"work": nil, base: os.ErrInvalid, "a b": os.ErrInvalid, `..\x`: os.ErrInvalid,
	} {
		err := checkDisks([]workload.Disk{
			{Name: base, Path: "", ReadOnly: true}, {Name: name, Path: "", ReadOnly: false},
		})
		if !errors.Is(err, want) {
			t.Errorf("%q: %v", name, err)
		}
	}
}

// Destroy came before each of these reports, unless there is none.
func TestExit(t *testing.T) {
	t.Parallel()

	for report, want := range map[string]workload.VMExit{
		`{"Status":0,"ExitType":"GracefulExit"}`: {Status: 0, Reason: workload.VMStopped},
		`{"ExitType":"ForcedExit"}`:              {Status: 0, Reason: workload.VMDestroyed},
		"":                                       {Status: -1, Reason: workload.VMFailed},
	} {
		if got := exit(report, nil, report != ""); got != want {
			t.Errorf("exit(%q) = %+v", report, got)
		}
	}
}

// read returns the content of a test's file.
func read(t *testing.T, path string) []byte {
	t.Helper()

	data, err := os.ReadFile(path) //nolint:gosec // The test reads a file that it made.
	if err != nil {
		t.Fatal(err)
	}

	return data
}

// sources makes a writable and then a read-only raw disk of size bytes each.
func sources(t *testing.T, size int) []workload.Disk {
	t.Helper()

	dir := t.TempDir()
	disks := []workload.Disk{
		{Name: "work", Path: filepath.Join(dir, "work"), ReadOnly: false},
		{Name: base, Path: filepath.Join(dir, base), ReadOnly: true},
	}

	for _, disk := range disks {
		err := os.WriteFile(disk.Path, bytes.Repeat([]byte(disk.Name[:1]), size), 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}

	return disks
}

// sameFile reports whether two paths lead to one file.
func sameFile(t *testing.T, first, second string) bool {
	t.Helper()

	one, err := os.Stat(first)
	other, otherErr := os.Stat(second)

	err = errors.Join(err, otherErr)
	if err != nil {
		t.Fatal(err)
	}

	return os.SameFile(one, other)
}

// The VM gets files in its folder alone, and none of them is a read-only source.
func TestMakeDisks(t *testing.T) {
	t.Parallel()

	disks, dir := sources(t, diskSize), t.TempDir()
	shared := read(t, disks[1].Path)

	made, err := makeDisks(t.Context(), dir, disks)
	if err != nil || len(made) != len(disks) {
		t.Fatalf("made %v: %v", made, err)

		return // nilaway doesn't know that Fatalf stops.
	}

	for i, disk := range made {
		if disk.Path != filepath.Join(dir, disks[i].Name+".vhd") {
			t.Errorf("the VM gets %s", disk.Path)
		}

		if sameFile(t, disk.Path, disks[i].Path) == disk.ReadOnly {
			t.Errorf("%s: only a writable disk is its source", disk.Name)
		}

		data := read(t, disk.Path)
		if len(data) != diskSize+sectorSize || data[0] != disk.Name[0] {
			t.Errorf("%s has %d bytes", disk.Name, len(data))
		}
	}

	if !bytes.Equal(read(t, disks[1].Path), shared) {
		t.Error("the read-only source changed")
	}
}

// A file that's in the folder already stays, and the call leaves no other.
func TestMakeDisksTaken(t *testing.T) {
	t.Parallel()

	disks, dir := sources(t, diskSize), t.TempDir()
	taken := filepath.Join(dir, base+".vhd")

	err := os.WriteFile(taken, []byte(base), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	_, err = makeDisks(t.Context(), dir, disks)
	left, readErr := os.ReadDir(dir)

	if !errors.Is(err, os.ErrExist) || readErr != nil || len(left) != 1 ||
		string(read(t, taken)) != base {
		t.Errorf("left %v: %v, %v", left, err, readErr)
	}
}

// ending is a context that ends at its second check, which is during the copy.
type ending struct {
	context.Context //nolint:containedctx // The type is a context that counts its checks.

	checks *atomic.Int32
}

func (e ending) Err() error {
	if e.checks.Add(1) > 1 {
		return context.Canceled
	}

	return nil
}

// rights is the access list of a file, which a grant changes.
func rights(t *testing.T, path string) string {
	t.Helper()

	list, err := windows.GetNamedSecurityInfo(
		path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION,
	)
	if err != nil {
		t.Fatal(err)
	}

	return list.String()
}

// It needs no Hyper-V: the start ends before its first call to the service.
func TestCanceledStart(t *testing.T) {
	t.Parallel()

	disks, dir := sources(t, 4*diskSize), t.TempDir()
	before := rights(t, disks[0].Path) + rights(t, disks[1].Path)
	ctx := ending{Context: t.Context(), checks: new(atomic.Int32)}

	running, err := Driver{Dir: dir, Console: nil}.boot(ctx, workload.Machine{
		Kernel: disks[1].Path, Initrd: disks[1].Path, CommandLine: "", VCPUs: 1,
		MemoryBytes: 1 << 30, GuestPort: 1024,
		Disks: []workload.Disk{disks[0], disks[1]},
	})
	canceled := errors.Is(err, context.Canceled)

	if running != nil || !canceled || !strings.Contains(err.Error(), "clone ") {
		t.Errorf("boot = %v, %v; want the copy to end", running, err)
	}

	left, err := os.ReadDir(dir)
	if err != nil || len(left) != 0 {
		t.Errorf("left %v: %v", left, err)
	}

	if after := rights(t, disks[0].Path) + rights(t, disks[1].Path); after != before {
		t.Errorf("the access lists went from %s to %s", before, after)
	}
}

// Without a Console, a file in the folder keeps the first MiB, until the VM ends.
func TestConsoleFile(t *testing.T) {
	t.Parallel()

	driver := Driver{Dir: t.TempDir(), Console: nil}

	console, log, err := driver.consoleWriter()
	if err != nil || console == nil || log == nil {
		t.Fatalf("consoleWriter() = %v, %v, %v", console, log, err)

		return // nilaway doesn't know that Fatalf stops.
	}

	_, err = console.Write(make([]byte, 2*consoleLimit))
	if err != nil {
		t.Fatal(err)
	}

	ended := new(machineVM)
	ended.log = log

	err = ended.release()
	if err != nil || !errors.Is(log.Close(), os.ErrClosed) {
		t.Errorf("release() = %v, and it has to close the file", err)
	}

	if size := len(read(t, filepath.Join(driver.Dir, consoleName))); size != consoleLimit {
		t.Errorf("the console's file has %d bytes", size)
	}
}

// The VM's end removes the disks that it made, and keeps their sources.
func TestReleaseDisks(t *testing.T) {
	t.Parallel()

	disks, dir := sources(t, diskSize), t.TempDir()

	made, err := makeDisks(t.Context(), dir, disks)
	if err != nil {
		t.Fatal(err)
	}

	ended := new(machineVM)
	ended.disks = made

	err = ended.release()
	left, readErr := os.ReadDir(dir)

	if err != nil || readErr != nil || len(left) != 0 || len(read(t, disks[0].Path)) == 0 {
		t.Errorf("after the VM's end, %v: %v, %v", left, err, readErr)
	}
}
