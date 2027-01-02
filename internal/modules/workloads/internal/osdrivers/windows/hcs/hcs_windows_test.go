// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hcs //nolint:testpackage // The document has no public name.

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Microsoft/go-winio"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

const work = "work"

func TestDocument(t *testing.T) {
	t.Parallel()

	text, err := document(workloads.Machine{
		Kernel:      `C:\w\kernel`,
		Initrd:      `C:\w\initrd`,
		CommandLine: "panic=1",
		VCPUs:       2,
		MemoryBytes: 1 << 30,
		Disks: []workloads.Disk{
			{Name: base, Path: `C:\w\vm\base.vhd`, ReadOnly: true},
			{Name: "scratch", Path: `C:\w\vm\scratch.vhd`, ReadOnly: false},
			{Name: work, Path: `C:\w\vm\work.vhd`, ReadOnly: false},
			{Name: "home", Path: `C:\w\vm\home.vhd`, ReadOnly: false},
			{Name: "image", Path: `C:\w\vm\image.vhd`, ReadOnly: true},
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
		`"KernelCmdLine":"console=ttyS0 afakt.luns=base,scratch,work,home,image panic=1"`,
		`"Scsi":{"0":{"Attachments":{` +
			`"0":{"Path":"C:\\w\\vm\\base.vhd","ReadOnly":true,"Type":"VirtualDisk"},` +
			`"1":{"Path":"C:\\w\\vm\\scratch.vhd","ReadOnly":false,"Type":"VirtualDisk"},` +
			`"2":{"Path":"C:\\w\\vm\\work.vhd","ReadOnly":false,"Type":"VirtualDisk"},` +
			`"3":{"Path":"C:\\w\\vm\\home.vhd","ReadOnly":false,"Type":"VirtualDisk"},` +
			`"4":{"Path":"C:\\w\\vm\\image.vhd","ReadOnly":true,"Type":"VirtualDisk"}}}}`,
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

// The answer depends on the computer, but a refusal names what's missing.
func TestCheckHost(t *testing.T) {
	t.Parallel()

	var driver Driver

	err := driver.CheckHost(t.Context())
	if err != nil && !errors.Is(err, ErrUnavailable) {
		t.Errorf("CheckHost() = %v; want nil or %v", err, ErrUnavailable)
	}
}

func TestAbsolute(t *testing.T) {
	t.Parallel()

	disks := []workloads.Disk{{Name: work, Path: work, ReadOnly: false}}

	machine, err := absolute(workloads.Machine{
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

// An account outside the group learns what to do.
func TestNotMember(t *testing.T) {
	t.Parallel()

	const want = "hcs is unavailable: add this account to Hyper-V Administrators"

	err := failure(notMember)
	if !errors.Is(err, ErrUnavailable) || fmt.Sprint(err) != want {
		t.Errorf("failure(notMember) = %v; want %q", err, want)
	}
}

// Only a missing file may keep its access list when the VM is gone.
func TestUnlessGone(t *testing.T) {
	t.Parallel()

	for result, want := range map[uintptr]error{
		0:          nil,
		0x80070002: nil, // ERROR_FILE_NOT_FOUND
		0x80070003: nil, // ERROR_PATH_NOT_FOUND
		0x80070005: os.ErrPermission,
		notMember:  ErrUnavailable,
	} {
		err := unlessGone(failure(result))
		if !errors.Is(err, want) {
			t.Errorf("%#x: got %v, want %v", result, err, want)
		}
	}
}

// It needs no Hyper-V: the test serves the pipe, as Windows does for a VM.
func TestConsole(t *testing.T) {
	t.Parallel()

	got, console := io.Pipe()
	guest := serveConsole(t, console)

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

// A console that takes nothing must not stall the guest's serial port.
func TestConsoleStalled(t *testing.T) {
	t.Parallel()

	unread, console := io.Pipe()

	t.Cleanup(func() { _ = unread.Close() })

	guest := serveConsole(t, console)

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

// serveConsole serves a serial port's pipe, connects the console to it, and
// returns the guest's end.
func serveConsole(t *testing.T, console io.Writer) net.Conn {
	t.Helper()

	pipe := `\\.\pipe\afakt-test-` + rand.Text()

	listener, err := winio.ListenPipe(pipe, nil)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = listener.Close() })

	accepted := make(chan net.Conn, 1)

	go func() {
		conn, err := listener.Accept()
		if err != nil {
			conn = nil
		}

		accepted <- conn
	}()

	conn, err := dialConsole(t.Context(), pipe, console)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	guest := <-accepted
	if guest == nil {
		t.Fatalf("the pipe took no connection") //nolint:revive // For the panic below.

		panic("unreachable") // nilaway doesn't know that Fatalf stops.
	}

	t.Cleanup(func() { _ = guest.Close() })

	return guest
}
