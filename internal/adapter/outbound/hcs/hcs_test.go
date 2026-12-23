// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build windows

package hcs //nolint:testpackage // The document and the footer have no public names.

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	diskSize = 1 << 20
	work     = "work"
)

func TestDocument(t *testing.T) {
	t.Parallel()

	text, err := document(workload.Machine{
		Kernel:      `C:\w\kernel`,
		Initrd:      `C:\w\initrd`,
		CommandLine: "panic=1",
		VCPUs:       2,
		MemoryBytes: 1 << 30,
		Disks: []workload.Disk{
			{Name: "base", Path: `C:\w\vm\base.vhd`, ReadOnly: true},
			{Name: "scratch", Path: `C:\w\vm\scratch.vhd`, ReadOnly: false},
			{Name: work, Path: `C:\w\vm\work.vhd`, ReadOnly: false},
		},
		GuestPort: 1024,
	}, `\\.\pipe\afakt-test`, "S-1-5-21-1")
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		// The first version with LinuxKernelDirect.
		`"SchemaVersion":{"Major":2,"Minor":2}`,
		`"ShouldTerminateOnLastHandleClosed":true`,
		`"KernelCmdLine":"console=ttyS0 afakt.luns=base,scratch,work panic=1"`,
		`"Scsi":{"0":{"Attachments":{` +
			`"0":{"Path":"C:\\w\\vm\\base.vhd","ReadOnly":true,"Type":"VirtualDisk"},` +
			`"1":{"Path":"C:\\w\\vm\\scratch.vhd","ReadOnly":false,"Type":"VirtualDisk"},` +
			`"2":{"Path":"C:\\w\\vm\\work.vhd","ReadOnly":false,"Type":"VirtualDisk"}}}}`,
		`"DefaultBindSecurityDescriptor":"D:P(A;;FA;;;S-1-5-21-1)"`,
		`"SizeInMB":1024`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the document lacks %s:\n%s", want, text)
		}
	}

	if !json.Valid([]byte(text)) || strings.Contains(text, "AllowWildcardBinds") {
		t.Errorf("document = %s", text)
	}
}

func TestAbsolute(t *testing.T) {
	t.Parallel()

	disks := []workload.Disk{{Name: work, Path: work, ReadOnly: false}}

	machine, err := absolute(workload.Machine{
		Kernel: "kernel", Initrd: "initrd", CommandLine: "", VCPUs: 0, MemoryBytes: 0,
		Disks: disks, GuestPort: 0,
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{machine.Kernel, machine.Initrd, machine.Disks[0].Path} {
		if !filepath.IsAbs(path) {
			t.Errorf("%s isn't absolute", path)
		}
	}

	if disks[0].Path != work {
		t.Errorf("the caller's disk has the path %s", disks[0].Path)
	}
}

// The second start finds the footer of the first, and adds no other.
func TestLayOut(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	disk := filepath.Join(root, work)
	data := bytes.Repeat([]byte("afakt!!!"), diskSize/8)

	err := os.WriteFile(disk, data, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	for range 2 {
		machine := workload.Machine{
			Kernel: "", Initrd: "", CommandLine: "", VCPUs: 0, MemoryBytes: 0,
			Disks: []workload.Disk{{Name: work, Path: disk, ReadOnly: false}}, GuestPort: 0,
		}

		err = layOut(filepath.Join(root, "vm"), &machine)
		if err != nil {
			t.Fatal(err)
		}

		got, err := os.ReadFile(machine.Disks[0].Path)
		if err != nil || got == nil {
			t.Fatalf("read the disk: %v", err)

			return // nilaway doesn't know that Fatalf stops.
		}

		if len(got) != diskSize+footerSize || !bytes.Equal(got[:diskSize], data) {
			t.Fatalf("the disk has %d bytes, or other data", len(got))
		}

		checkFooter(t, got[diskSize:])
	}
}

func checkFooter(t *testing.T, sector []byte) {
	t.Helper()

	sum := uint32(0)

	for i, value := range sector {
		if i < 64 || i >= 68 {
			sum += uint32(value)
		}
	}

	if binary.BigEndian.Uint32(sector[64:]) != ^sum {
		t.Error("the footer's checksum is wrong")
	}

	if binary.BigEndian.Uint64(sector[48:]) != diskSize {
		t.Error("the footer has another size")
	}
}

func TestLayOutRefusesPartOfASector(t *testing.T) {
	t.Parallel()

	disk := filepath.Join(t.TempDir(), "disk")

	err := os.WriteFile(disk, make([]byte, 700), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	_, grew, err := addFooter(disk)
	if err == nil || grew {
		t.Error("a disk that isn't whole sectors got a footer")
	}
}

// A failed layout takes back its folder, names and footers, and nothing else.
func TestLayOutFailure(t *testing.T) {
	t.Parallel()

	const good, bad = "base", "scratch"

	for name, second := range map[string]workload.Disk{
		"part of a sector": {Name: bad, Path: bad, ReadOnly: false},
		"no file":          {Name: bad, Path: "none", ReadOnly: false},
		"a name twice":     {Name: good, Path: good, ReadOnly: false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			root := t.TempDir()
			writeDisk(t, filepath.Join(root, good), diskSize)
			writeDisk(t, filepath.Join(root, bad), 700)
			writeDisk(t, filepath.Join(root, work), diskSize)

			// This one is a VHD before the layout that fails, and stays one.
			_, _, err := addFooter(filepath.Join(root, work))
			if err != nil {
				t.Fatal(err)
			}

			second.Path = filepath.Join(root, second.Path)
			first := filepath.Join(root, good)
			machine := machineWith(
				workload.Disk{Name: work, Path: filepath.Join(root, work), ReadOnly: false},
				workload.Disk{Name: good, Path: first, ReadOnly: true},
				second,
			)

			err = layOut(filepath.Join(root, "vm"), &machine)
			if err == nil {
				t.Fatal("the layout passed")
			}

			checkSize(t, first, diskSize)
			checkSize(t, filepath.Join(root, bad), 700)
			checkSize(t, filepath.Join(root, work), diskSize+footerSize)

			_, err = os.Stat(filepath.Join(root, "vm"))
			if !errors.Is(err, os.ErrNotExist) {
				t.Errorf("the folder is still there: %v", err)
			}

			if machine.Disks[1].Path != first {
				t.Errorf("the machine's disk has the path %s", machine.Disks[1].Path)
			}
		})
	}
}

func TestDiskNames(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"", "../esc", `..\esc`, "a b", "a,b", "Base", "fifteen-letters"} {
		root := t.TempDir()
		disk := filepath.Join(root, work)
		writeDisk(t, disk, diskSize)

		folder := filepath.Join(root, "vm")
		machine := machineWith(workload.Disk{Name: name, Path: disk, ReadOnly: false})

		err := layOut(folder, &machine)
		if !errors.Is(err, os.ErrInvalid) {
			t.Errorf("layOut took the name %q: %v", name, err)
		}

		_, err = document(machine, "pipe", "account")
		if !errors.Is(err, os.ErrInvalid) {
			t.Errorf("document took the name %q: %v", name, err)
		}

		checkSize(t, disk, diskSize)

		entries, err := os.ReadDir(root)
		if err != nil || len(entries) != 1 {
			t.Errorf("the name %q left %v: %v", name, entries, err)
		}
	}
}

// A size in whole sectors but not whole MiB, under a long path with spaces and
// other letters than ASCII's.
func TestLayOutOddSizeAndPath(t *testing.T) {
	t.Parallel()

	const size = diskSize + footerSize

	long := strings.Repeat("long", 25)
	root := filepath.Join(t.TempDir(), "a folder", "Grüße Ωμέγα", long, long, long)

	err := os.MkdirAll(root, 0o700)
	if err != nil {
		t.Fatal(err)
	}

	disk := filepath.Join(root, "a disk")
	writeDisk(t, disk, size)

	machine := machineWith(workload.Disk{Name: work, Path: disk, ReadOnly: false})

	for range 2 {
		err = layOut(filepath.Join(root, "vm"), &machine)
		if err != nil {
			t.Fatal(err)
		}

		checkSize(t, disk, size+footerSize)

		// The next start gets the caller's path again.
		machine.Disks[0].Path = disk
	}

	got, err := os.ReadFile(filepath.Clean(disk))
	if err != nil || got == nil || len(got) != size+footerSize {
		t.Fatalf("read the disk: %d bytes, %v", len(got), err)

		return // nilaway doesn't know that Fatalf stops.
	}

	if binary.BigEndian.Uint64(got[size+48:]) != size {
		t.Error("the footer has another size")
	}
}

func TestFooterIdentity(t *testing.T) {
	t.Parallel()

	first, second := footer(diskSize), footer(diskSize)
	if bytes.Equal(first[68:84], second[68:84]) {
		t.Errorf("two disks share the identity %x", first[68:84])
	}
}

func machineWith(disks ...workload.Disk) workload.Machine {
	return workload.Machine{
		Kernel: "", Initrd: "", CommandLine: "", VCPUs: 0, MemoryBytes: 0,
		Disks: disks, GuestPort: 0,
	}
}

func writeDisk(t *testing.T, path string, size int) {
	t.Helper()

	err := os.WriteFile(path, make([]byte, size), 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

func checkSize(t *testing.T, path string, want int64) {
	t.Helper()

	info, err := os.Stat(path)
	if err != nil || info == nil {
		t.Fatalf("find the disk: %v", err)

		return // nilaway doesn't know that Fatalf stops.
	}

	if info.Size() != want {
		t.Errorf("%s has %d bytes, not %d", path, info.Size(), want)
	}
}

// vmAccount stands for the account of one VM. No such VM has to exist.
const vmAccount = "S-1-5-83-1-1-2-3-4"

// It needs no Hyper-V: this account may open the pipe too.
func TestConsole(t *testing.T) {
	t.Parallel()

	got, console := io.Pipe()
	guest := dialConsole(t, console)

	const text = "Linux version\n"

	_, err := io.WriteString(guest, text)
	if err != nil {
		t.Fatal(err)
	}

	line := make([]byte, len(text))

	_, err = io.ReadFull(got, line)
	if err != nil || string(line) != text {
		t.Errorf("the console got %q: %v", line, err)
	}
}

// Only this VM's account gets in beside the owner, to read and write.
func TestConsoleAccess(t *testing.T) {
	t.Parallel()

	conn := dialConsole(t, io.Discard)

	file, ok := conn.(interface{ Fd() uintptr })
	if !ok {
		t.Fatalf("%T has no handle", conn)
	}

	descriptor, err := windows.GetSecurityInfo(
		windows.Handle(file.Fd()), windows.SE_KERNEL_OBJECT, windows.DACL_SECURITY_INFORMATION,
	)
	if err != nil || descriptor == nil {
		t.Fatalf("read the pipe's access list: %v", err)

		return // nilaway doesn't know that Fatalf stops.
	}

	access := descriptor.String()
	// 0x12019f is what generic read and write mean for a file or a pipe.
	if strings.Count(access, "(") != 2 ||
		!strings.Contains(access, "(A;;0x12019f;;;"+vmAccount+")") {
		t.Errorf("the pipe has the access list %s", access)
	}
}

// A console that takes nothing must not stall the guest's serial port.
func TestConsoleStalled(t *testing.T) {
	t.Parallel()

	unread, console := io.Pipe()

	t.Cleanup(func() { _ = unread.Close() })

	guest := dialConsole(t, console)

	err := guest.SetWriteDeadline(time.Now().Add(30 * time.Second))
	if err != nil {
		t.Fatal(err)
	}

	output := make([]byte, 4096)
	for range 2 * consoleBacklog / len(output) {
		_, err = guest.Write(output)
		if err != nil {
			t.Fatalf("the guest's output stalled: %v", err)
		}
	}
}

// dialConsole serves a console and connects to it as the guest does.
func dialConsole(t *testing.T, console io.Writer) net.Conn {
	t.Helper()

	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil || user == nil {
		t.Fatalf("find this account: %v", err) //nolint:revive // For the panic below.

		panic("unreachable") // nilaway doesn't know that Fatalf stops.
	}

	pipe := `\\.\pipe\afakt-test-` + rand.Text()

	listener, err := listenConsole(pipe, user.User.Sid.String(), vmAccount, console)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = listener.Close() })

	limit := 10 * time.Second

	guest, err := winio.DialPipe(pipe, &limit)
	if err != nil || guest == nil {
		t.Fatalf("connect to the console: %v", err) //nolint:revive // For the panic below.

		panic("unreachable") // nilaway doesn't know that Fatalf stops.
	}

	t.Cleanup(func() { _ = guest.Close() })

	return guest
}
