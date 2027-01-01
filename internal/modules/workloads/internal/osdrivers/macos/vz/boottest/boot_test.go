// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin

// Package boottest_test boots this commit's guest through the vz driver. Run it
// with images/vm-base/driver-test.sh.
package boottest_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/bootfiles"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/imagedisk"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/supervisor/boottest"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/macos/vz"
)

// errortype has to know how the type is used.
var _ error = unix.Errno(0)

const (
	guestPort   = 29174 // The port that the guest dials.
	bootLimit   = time.Minute
	refusalWait = 20 * time.Second

	readerPause = 5 * time.Second

	memory      = 2 << 30
	scratchSize = 2 << 30
	workSize    = 1 << 28

	// newScratch is what afakt adds for a scratch disk without data, so the guest
	// doesn't read all of it before it formats it.
	newScratch = " afakt.scratch.blank=1"
)

// machine describes a VM with a fresh scratch disk over the published files in
// inputs, with an initrd that has the certificates of this boot. Without a workspace
// disk in work, the VM gets a blank one, which it formats as a workload's first boot
// does. The image's disk stays in inputs, for all tests.
func machine(
	t *testing.T, work string, command ...string,
) (workloads.Machine, boottest.Config) {
	t.Helper()

	dir, inputs := t.TempDir(), inputs(t)
	base := filepath.Join(inputs, "base")
	scratch, signed := filepath.Join(dir, "scratch"), filepath.Join(dir, "initrd.signed")

	var workErr error

	firstBoot := ""
	if work == "" {
		work, firstBoot = filepath.Join(dir, "workspace"), vmprovider.FirstBoot
		workErr = errors.Join(os.WriteFile(work, nil, 0o600), os.Truncate(work, workSize))
	}

	host, credentials, err := bootfiles.New("workload_01boottest")
	cache, cacheErr := imagedisk.Open(filepath.Join(inputs, "images"))
	image, imageErr := cache.Image(t.Context(), filepath.Join(inputs, "oci"), "arm64", "")
	image.WorkingDir = "/workspace" // Not the image's /go: the next boot reads these files.
	err = errors.Join(err, workErr, cacheErr, imageErr, os.WriteFile(scratch, nil, 0o600),
		os.Truncate(scratch, scratchSize),
		credentials.WriteInitrd(filepath.Join(inputs, "initrd"), signed))
	if err != nil {
		t.Fatal(err)
	}

	args := "panic=1 afakt.packs=none" + newScratch
	disks := []workloads.Disk{
		{Name: "base", Path: base, ReadOnly: true},
		{Name: "scratch", Path: scratch, ReadOnly: false},
		{Name: "work", Path: work, ReadOnly: false},
		{Name: "image", Path: image.Disk, ReadOnly: true},
	}

	for _, disk := range disks[:3] {
		info, err := os.Stat(disk.Path)
		if err != nil || info == nil {
			// A panic, because nilaway doesn't know that t.Fatal ends the test.
			panic(fmt.Sprint("measure a disk: ", err))
		}

		args += fmt.Sprintf(" afakt.%s=%d", disk.Name, info.Size())
	}

	config := boottest.Config{
		Host: host, Create: image.Container(command),
		SignedIn: func() {
			err := bootfiles.DiscardInitrd(signed)
			if err != nil {
				t.Error(err)
			}
		},
	}

	return workloads.Machine{
		Kernel: filepath.Join(inputs, "kernel"), Initrd: signed,
		CommandLine: args + firstBoot,
		VCPUs:       2, MemoryBytes: memory, GuestPort: guestPort, Disks: disks,
	}, config
}

func inputs(t *testing.T) string {
	t.Helper()

	folder := os.Getenv("AFAKT_VZ_TEST")
	if folder == "" {
		t.Fatal("run images/vm-base/driver-test.sh, which sets AFAKT_VZ_TEST")
	}

	return folder
}

// setup is a machine with the driver that starts it.
func setup(t *testing.T, work string, command ...string) boottest.Boot {
	t.Helper()

	spec, config := machine(t, work, command...)
	console := new(bytes.Buffer)

	return boottest.Boot{
		Driver: vz.Driver{Console: console}, Machine: spec, Config: config,
		Console: console.String, Crashes: false,
	}
}

// hold finds the process of a VM. macOS ends it with the VM.
func hold(t *testing.T, _ int, scratch string) func(limit time.Duration) {
	t.Helper()

	pid := vmProcess(t, scratch)

	return func(limit time.Duration) {
		var err error
		for began := time.Now(); err == nil && time.Since(began) < limit; {
			time.Sleep(time.Millisecond)

			err = unix.Kill(pid, 0) // It only asks whether the process is there.
		}

		if !errors.Is(err, unix.ESRCH) {
			t.Fatalf("the VM's process after %v: %v", limit, err)
		}
	}
}

//nolint:paralleltest // It logs times, so it runs alone.
func TestBoot(t *testing.T) {
	boottest.Run(t, boottest.System{Boot: setup, Hold: hold, Kernel: "vz-arm64"})
}

//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestTerminal(t *testing.T) {
	guest := setup(t, "").Launch(t)
	terminal, sleep := boottest.Command("stty", "size"), boottest.Command("sleep", "60")
	terminal.Tty, terminal.TtySize = new(true), &guestv1.TtySize{Width: 80, Height: 24}

	guest.Expect(`"24 80\r\n" "" 0 <nil>`, "", terminal)

	// The terminal echoes the line, which arrives after the new size.
	resized := boottest.Command("sh", "-c", "read -r _; stty size")
	resized.Tty, resized.TtySize = terminal.Tty, terminal.TtySize

	err := guest.Begin(resized)
	if err == nil {
		err = guest.Resize(resized.Id, guestv1.TtySize{Width: 120, Height: 40})
	}

	if err != nil {
		t.Fatal(err)
	}

	guest.ExpectEnd(`"\r\n40 120\r\n" "" 0 <nil>`, "\n", resized.Id)
	time.AfterFunc(time.Second, func() {
		_ = guest.Signal(sleep.Id, "TERM")
	})
	guest.Expect(`"" "" 143 <nil>`, "", sleep)
	guest.Stop()
}

// The second boot has the first one's workspace, and is held open.
//
//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestAttach(t *testing.T) {
	boot := setup(t, "", "sh", "-c",
		"touch started; head -c 3000000 /dev/zero | tr '\\0' x; exit 5")
	guest := boot.Launch(t)

	time.Sleep(time.Second)

	err := guest.Begin(boottest.Command("true"))
	if err == nil || !strings.Contains(err.Error(), "container_not_running") {
		t.Errorf("a command before the main process: %v", err)
	}

	guest.ExpectMain(fmt.Sprintf(`%q "" 5 <nil>`, strings.Repeat("x", 3_000_000)))

	code, err := guest.MainExit()
	if err != nil || code != 5 {
		t.Errorf("the main process ended with %d, %v", code, err)
	}

	guest.Stop()

	guest = setup(t, boot.Disk("work")).Launch(t)
	guest.Expect(`"started\n" "" 0 <nil>`, "", boottest.Command("ls", "started"))
	guest.Stop()
}

// Four VMs start at the same moment, because the guest's kernel once crashed only
// then. Parallel subtests wait for the end of this function, and then all go on.
//
//nolint:paralleltest // Only its own VMs run beside each other.
func TestFourAtOnce(t *testing.T) {
	for number := range 4 {
		boot := setup(t, "")

		t.Run(strconv.Itoa(number), func(t *testing.T) {
			t.Parallel()

			guest := boot.Launch(t)
			guest.Expect(`"works\n" "" 0 <nil>`, "", boottest.Command("echo", "works"))
			guest.Stop()
		})
	}
}

// Nobody has told this guest that its scratch disk is empty, so it looks for data
// itself, and stops before it formats a disk that has some. The console of this
// failed start says why.
//
//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestScratchWithData(t *testing.T) {
	boot := setup(t, "")
	boot.Machine.CommandLine = strings.Replace(boot.Machine.CommandLine, newScratch, "", 1)
	boot.Crashes = true

	const last = scratchSize - 1<<19

	disk, err := os.OpenFile(boot.Disk("scratch"), os.O_RDWR, 0)
	if err != nil || disk == nil {
		panic(fmt.Sprint("open the scratch disk: ", err))
	}

	defer func() { _ = disk.Close() }()

	_, err = disk.WriteAt([]byte("x"), last)
	if err != nil {
		t.Fatal(err)
	}

	guest := boot.Start(t)

	// The VM restarts whenever its init fails, so it never ends by itself. An
	// ordinary guest dials in within a second, or a few on a busy Mac.
	time.AfterFunc(refusalWait, func() { _ = guest.Guest().Close() })

	conn, err := guest.Guest().Accept()
	if err == nil {
		_ = conn.Close()

		t.Error("the guest started")
	}

	// mkfs.ext4 writes the superblock into the first blocks.
	first, late := make([]byte, 1<<20), make([]byte, 1)
	_, firstErr := disk.ReadAt(first, 0)
	_, lateErr := disk.ReadAt(late, last)

	if errors.Join(firstErr, lateErr) != nil || late[0] != 'x' ||
		!bytes.Equal(first, make([]byte, len(first))) {
		t.Errorf("the guest changed the disk: %v, %v", firstErr, lateErr)
	}

	guest.End() // The console is whole after this.

	if want := "scratch is not blank"; !strings.Contains(boot.Console(), want) {
		t.Errorf("the console doesn't say %q: %q", want, boot.Console())
	}
}

// vmProcess finds the process in which macOS runs the VM that holds disk. Other
// VMs on this Mac don't hold it.
func vmProcess(t *testing.T, disk string) int {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), bootLimit)
	defer cancel()

	//nolint:gosec // A file in the test's own folder.
	holders, err := exec.CommandContext(ctx, "/usr/sbin/lsof", "-t", "--", disk).Output()
	if err != nil {
		t.Fatalf("lsof: %v", err)
	}

	var found []int

	for _, field := range strings.Fields(string(holders)) {
		//nolint:gosec // A PID from lsof.
		name, err := exec.CommandContext(ctx, "/bin/ps", "-o", "comm=", "-p", field).Output()
		if err != nil ||
			!strings.Contains(string(name), "com.apple.Virtualization.VirtualMachine") {
			continue
		}

		pid, err := strconv.Atoi(field)
		if err != nil {
			t.Fatal(err)
		}

		found = append(found, pid)
	}

	if len(found) != 1 {
		// A panic, because nilaway doesn't know that t.Fatal ends the test.
		panic(fmt.Sprintf("the processes that run the VM: %v, its disk: %q", found, holders))
	}

	return found[0]
}

// A VM fails when the process that macOS runs it in dies.
//
//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestFailedVM(t *testing.T) {
	boot := setup(t, "")
	guest := boot.Launch(t)
	pid := vmProcess(t, boot.Disk("scratch"))
	began := time.Now()

	err := unix.Kill(pid, unix.SIGKILL)
	if err != nil {
		t.Fatal(err)
	}

	guest.Ends(workloads.VMExit{Status: -1, Reason: workloads.VMFailed})
	t.Logf("kill to the VM's end: %v", time.Since(began))
}

// A program in the container dials the guest's port 200 times after the sign-in.
//
//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestStray(t *testing.T) {
	helper, err := os.ReadFile(filepath.Join(inputs(t), "dial"))
	if err != nil {
		t.Fatal(err)
	}

	guest := setup(t, "").Launch(t)

	err = guest.Guest().Close() // The supervisor closes the port at the sign-in.
	if err != nil {
		t.Fatal(err)
	}

	guest.Expect(`"connected 0, connection reset by peer\n" "" 0 <nil>`, string(helper),
		boottest.Command("sh", "-c", "cat >/tmp/dial && chmod +x /tmp/dial && /tmp/dial"))
	guest.Expect(`"works\n" "" 0 <nil>`, "", boottest.Command("echo", "works"))
	guest.Stop()
}

// slowReader hashes a command's output. It pauses once it has got as many bytes as
// each entry of pauses says.
type slowReader struct {
	hash.Hash

	got    int
	pauses []int
}

func (r *slowReader) Write(data []byte) (int, error) {
	r.got += len(data)
	for len(r.pauses) > 0 && r.got >= r.pauses[0] {
		time.Sleep(readerPause)

		r.pauses = r.pauses[1:]
	}

	return r.Hash.Write(data)
}

// The first pause holds up the command, because the guest keeps at most 16 MiB of
// its output. The command has ended long before the second one is over.
//
//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestSlowReader(t *testing.T) {
	const size = 30<<20 + 8<<10

	guest := setup(t, "").Launch(t)

	command := boottest.Command("sh", "-c",
		fmt.Sprintf("head -c %d /dev/urandom | tee sent; exit 7", size))

	err := guest.Begin(command)
	if err != nil {
		t.Fatal(err)
	}

	reader := &slowReader{Hash: sha256.New(), got: 0, pauses: []int{1 << 20, size - 8<<10}}

	code, err := guest.Copy(command.Id, reader, os.Stderr)
	if err != nil || code != 7 || reader.got != size || len(reader.pauses) != 0 {
		t.Errorf("got %d of %d bytes, exit code %d, %v", reader.got, size, code, err)
	}

	guest.Expect(fmt.Sprintf(`"%x  -\n" "" 0 <nil>`, reader.Sum(nil)), "",
		boottest.Command("sh", "-c", "sha256sum <sent"))
	guest.Stop()
}
