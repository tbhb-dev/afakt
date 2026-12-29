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
	"encoding/pem"
	"errors"
	"fmt"
	"hash"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/outbound/imagedisk"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/adapter/supervisor/boottest"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/macos/vz"
	"go.tbhb.dev/afakt/internal/support/guestconn"
)

// errortype has to know how the type is used.
var _ error = unix.Errno(0)

const (
	guestPort   = 29173 // The port that the guest dials.
	bootLimit   = time.Minute
	refusalWait = 20 * time.Second

	readerPause = 5 * time.Second

	memory      = 2 << 30
	scratchSize = 2 << 30

	// newScratch is what afakt adds for a scratch disk without data, so the guest
	// doesn't read all of it before it formats it.
	newScratch = " afakt.scratch.blank=1"
)

// machine describes a VM with a fresh scratch disk over the published files in
// inputs, with an initrd that has the certificates of this boot. Without a workspace
// disk in work, the VM gets a new one. The image's disk stays in inputs, for all tests.
func machine(
	t *testing.T, work string, command ...string,
) (workload.Machine, supervisor.Config) {
	t.Helper()

	dir, inputs := t.TempDir(), inputs(t)
	base := filepath.Join(inputs, "base")
	scratch, signed := filepath.Join(dir, "scratch"), filepath.Join(dir, "initrd.signed")

	var cloneErr error

	if work == "" {
		work = filepath.Join(dir, "workspace")
		cloneErr = unix.Clonefile(filepath.Join(inputs, "workspace.ext4"), work, 0)
	}

	host, credentials, err := guestconn.New()
	cache, cacheErr := imagedisk.Open(filepath.Join(inputs, "images"))
	image, imageErr := cache.Image(t.Context(), filepath.Join(inputs, "oci"), "arm64", "")
	image.WorkingDir = "/workspace" // Not the image's /go: the next boot reads these files.
	err = errors.Join(err, cloneErr, cacheErr, imageErr, os.WriteFile(scratch, nil, 0o600),
		os.Truncate(scratch, scratchSize),
		credentials.WriteInitrd(filepath.Join(inputs, "initrd"), signed))
	if err != nil {
		t.Fatal(err)
	}

	args := "panic=1 afakt.packs=none" + newScratch
	disks := []workload.Disk{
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

	//nolint:exhaustruct_v5 // connect sets the rest.
	config := supervisor.Config{
		Host: host, Create: image.Container(command),
		SignedIn: func() {
			err := guestconn.DiscardInitrd(signed)
			if err != nil {
				t.Error(err)
			}
		},
	}

	return workload.Machine{
		Kernel: filepath.Join(inputs, "kernel"), Initrd: signed,
		CommandLine: args, VCPUs: 2, MemoryBytes: memory, GuestPort: guestPort, Disks: disks,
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
	stream := guest.Begin("exec", resized)

	err := stream.Resize(guestv1.TtySize{Width: 120, Height: 40})
	if err != nil {
		t.Error(err)
	}

	guest.ExpectEnd(`"\r\n40 120\r\n" "" 0 <nil>`, "\n", stream)
	time.AfterFunc(time.Second, func() {
		//nolint:exhaustruct_v5 // the command alone
		_, _ = guest.Call("signal", guestv1.SignalParams{TaskId: &sleep.Id, Signal: "TERM"})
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

	_, err := guest.Call("exec", boottest.Command("true"))
	if err == nil || !strings.Contains(err.Error(), "container_not_running") {
		t.Errorf("a command before the main process: %v", err)
	}

	guest.ExpectMain(fmt.Sprintf(`%q "" 5 <nil>`, strings.Repeat("x", 3_000_000)))

	if code := <-guest.Exits; code != 5 {
		t.Errorf("the main process ended with %d", code)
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

	guest.Ends(workload.VMExit{Status: -1, Reason: workload.VMFailed})
	t.Logf("kill to the VM's end: %v", time.Since(began))
}

// holds reports whether a disk has data anywhere, also in blocks without a file.
func holds(t *testing.T, disk string, data []byte) bool {
	t.Helper()

	file, err := os.Open(disk) //nolint:gosec // A file in the test's own folder.
	if err != nil || file == nil {
		panic(fmt.Sprint("open a disk: ", err))
	}

	defer func() { _ = file.Close() }()

	info, err := file.Stat()
	if err != nil || info == nil {
		panic(fmt.Sprint("measure a disk: ", err))
	}

	all, err := unix.Mmap(int(file.Fd()), 0, int(info.Size()), unix.PROT_READ, unix.MAP_SHARED)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = unix.Munmap(all) }()

	return bytes.Contains(all, data)
}

// The guest's own key isn't on its disks. A command writes another key to both of
// them, and the same search finds that one.
//
//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestBootKey(t *testing.T) {
	boot := setup(t, "")
	signed, err := os.ReadFile(boot.Machine.Initrd)
	_, another, anotherErr := guestconn.New()
	_, end, _ := bytes.Cut(signed, []byte("guestconn/client.key\x00"))
	own, _ := pem.Decode(bytes.TrimLeft(end, "\x00"))
	written, _ := pem.Decode(another.ClientKey)

	if own == nil || written == nil {
		panic(fmt.Sprint("read the keys: ", errors.Join(err, anotherErr)))
	}

	guest := boot.Launch(t)

	_, err = os.Stat(boot.Machine.Initrd)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the host's initramfs after the sign-in: %v", err)
	}

	guest.Expect(`"" "" 0 <nil>`, string(another.ClientKey)+string(written.Bytes),
		boottest.Command("sh", "-c", "tee /workspace/key >/tmp/key"))
	guest.Stop()

	for _, disk := range boot.Machine.Disks[1:3] {
		for key, want := range map[*pem.Block]bool{own: false, written: true} {
			text := holds(t, disk.Path, pem.EncodeToMemory(key))

			der := holds(t, disk.Path, key.Bytes)
			if text != want || der != want {
				t.Errorf("%s has a key as PEM: %v, as DER: %v, want %v", disk.Name, text, der, want)
			}
		}
	}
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

	stream, err := guest.Call("exec", boottest.Command("sh", "-c",
		fmt.Sprintf("head -c %d /dev/urandom | tee sent; exit 7", size)))
	if err != nil || stream == nil {
		panic(fmt.Sprint("start the command: ", err))
	}

	reader := &slowReader{Hash: sha256.New(), got: 0, pauses: []int{1 << 20, size - 8<<10}}

	code, err := stream.Copy(reader, os.Stderr)
	if err != nil || code != 7 || reader.got != size || len(reader.pauses) != 0 {
		t.Errorf("got %d of %d bytes, exit code %d, %v", reader.got, size, code, err)
	}

	guest.Expect(fmt.Sprintf(`"%x  -\n" "" 0 <nil>`, reader.Sum(nil)), "",
		boottest.Command("sh", "-c", "sha256sum <sent"))
	guest.Stop()
}
