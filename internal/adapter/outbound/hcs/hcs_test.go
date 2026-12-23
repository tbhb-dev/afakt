// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build windows

package hcs //nolint:testpackage // The document has no public name.

import (
	"crypto/rand"
	"encoding/json"
	"io"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

const work = "work"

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
