// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build windows

package hcs //nolint:testpackage // The document and the footer have no public names.

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"io"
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

	err = addFooter(disk)
	if err == nil {
		t.Error("a disk that isn't whole sectors got a footer")
	}
}

// It needs no Hyper-V: this account may open the pipe too.
func TestConsole(t *testing.T) {
	t.Parallel()

	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil || user == nil {
		t.Fatalf("find this account: %v", err)

		return // nilaway doesn't know that Fatalf stops.
	}

	pipe := `\\.\pipe\afakt-test-` + rand.Text()
	got, console := io.Pipe()

	listener, err := listenConsole(pipe, user.User.Sid.String(), console)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = listener.Close() }()

	limit := 10 * time.Second

	guest, err := winio.DialPipe(pipe, &limit)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = guest.Close() }()

	const text = "Linux version\n"

	_, err = io.WriteString(guest, text)
	if err != nil {
		t.Fatal(err)
	}

	line := make([]byte, len(text))

	_, err = io.ReadFull(got, line)
	if err != nil || string(line) != text {
		t.Errorf("the console got %q: %v", line, err)
	}
}
