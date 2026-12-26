// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin

// Package boottest_test boots this commit's guest through the vz driver. Run it
// with images/vm-base/driver-test.sh.
package boottest_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/pem"
	"errors"
	"fmt"
	"hash"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/adapter/outbound/imagedisk"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/macos/vz"
	"go.tbhb.dev/afakt/internal/support/guestconn"
)

// errortype has to know how the type is used.
var _ error = unix.Errno(0)

const (
	bootLimit   = time.Minute
	refusalWait = 20 * time.Second

	refusalLimit, powerOffLimit = 15 * time.Second, 5 * time.Second

	readerPause = 5 * time.Second
	// starter is set in the process that TestKilledStarter kills.
	starter = "AFAKT_VZ_STARTER"

	memory      = 2 << 30
	scratchSize = 2 << 30

	consoleLimit = 64 << 10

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

// boot starts a VM, and destroys it after the test. console gets what the guest
// writes there, and a failed test shows it.
//
//nolint:ireturn // The VMDriver port returns the VM port.
func boot(t *testing.T, spec workload.Machine, console *bytes.Buffer) port.VM {
	t.Helper()

	driver := vz.Driver{Console: console}

	running, err := driver.Start(t.Context(), spec)
	if err != nil || running == nil {
		panic(fmt.Sprint("start: ", err))
	}

	t.Cleanup(func() {
		destroy(t, running) // The console is whole after this.

		if t.Failed() {
			t.Logf("the guest's console:\n%.*s", consoleLimit, console.String())
		}
	})

	return running
}

// start boots a VM, signs its guest in, and has it make the container.
//
//nolint:ireturn // The VMDriver port returns the VM port.
func start(t *testing.T, work string, command ...string) (port.VM, guest, workload.Machine) {
	t.Helper()

	spec, config := machine(t, work, command...)
	running, connected := launch(t, spec, config)

	return running, connected, spec
}

// launch does what start does, with a machine that the test has already.
//
//nolint:ireturn // The VMDriver port returns the VM port.
func launch(t *testing.T, spec workload.Machine, config supervisor.Config) (port.VM, guest) {
	t.Helper()

	began := time.Now()
	running := boot(t, spec, new(bytes.Buffer))

	connected, err := connect(t, running.Guest(), config)
	if err != nil {
		t.Fatal(err)
	}

	t.Logf("start to the guest's container: %v", time.Since(began))

	return running, connected
}

func destroy(t *testing.T, running port.VM) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), bootLimit)
	defer cancel()

	err := running.Destroy(ctx)
	if err != nil {
		t.Errorf("destroy: %v", err)
	}
}

// ends checks how the VM ended and that its guest port closed.
func ends(t *testing.T, running port.VM, want workload.VMExit) {
	t.Helper()

	select {
	case exit := <-running.Exited():
		if exit != want {
			t.Fatalf("exit = %+v, want %+v", exit, want)
		}
	case <-time.After(bootLimit):
		t.Fatal("the VM didn't end")
	}

	_, err := running.Guest().Accept()
	if !errors.Is(err, net.ErrClosed) {
		t.Fatalf("accept after the VM's end: %v", err)
	}
}

// stop saves the workspace, after which the VM ends by itself.
func stop(t *testing.T, running port.VM, connected guest) {
	t.Helper()

	began := time.Now()

	err := connected.Save(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	ends(t, running, workload.VMExit{Status: 0, Reason: workload.VMStopped})
	t.Logf("save to the VM's end: %v", time.Since(began))
}

// The second boot has the first one's workspace. Its main process prints a file
// of that.
//
//nolint:paralleltest // It logs times, so it runs alone.
func TestBootAndShutdown(t *testing.T) {
	running, connected, spec := start(t, "")

	connected.expect(`"abc" "err\n" 7 <nil>`, "abc", "exec",
		command("sh", "-c", "cat; echo err >&2; exit 7"))
	connected.expect(`"/workspace\n1000\n" "" 0 <nil>`, "", "exec",
		command("sh", "-c", "pwd; id -u; echo kept >kept"))

	terminal, sleep := command("stty", "size"), command("sleep", "60")
	terminal.Tty, terminal.TtySize = new(true), &guestv1.TtySize{Width: 80, Height: 24}

	connected.expect(`"24 80\r\n" "" 0 <nil>`, "", "exec", terminal)

	// The terminal echoes the line, which arrives after the new size.
	resized := command("sh", "-c", "read -r _; stty size")
	resized.Tty, resized.TtySize = terminal.Tty, terminal.TtySize
	stream := connected.begin("exec", resized)

	err := stream.Resize(guestv1.TtySize{Width: 120, Height: 40})
	if err != nil {
		t.Error(err)
	}

	connected.expectEnd(`"\r\n40 120\r\n" "" 0 <nil>`, "\n", stream)
	time.AfterFunc(time.Second, func() {
		//nolint:exhaustruct_v5 // the command alone
		_, _ = connected.call("signal", guestv1.SignalParams{TaskId: &sleep.Id, Signal: "TERM"})
	})
	connected.expect(`"" "" 143 <nil>`, "", "exec", sleep)
	stop(t, running, connected)

	running, connected, _ = start(t, spec.Disks[2].Path, "sh", "-c", "pwd; cat kept")
	connected.expectMain(`"/workspace\nkept\n" "" 0 <nil>`)
	stop(t, running, connected)
}

// The second boot has the first one's workspace, and is held open.
//
//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestAttach(t *testing.T) {
	running, connected, spec := start(t, "", "sh", "-c",
		"touch started; head -c 3000000 /dev/zero | tr '\\0' x; exit 5")

	time.Sleep(time.Second)

	_, err := connected.call("exec", command("true"))
	if err == nil || !strings.Contains(err.Error(), "container_not_running") {
		t.Errorf("a command before the main process: %v", err)
	}

	connected.expectMain(fmt.Sprintf(`%q "" 5 <nil>`, strings.Repeat("x", 3_000_000)))

	if code := <-connected.exits; code != 5 {
		t.Errorf("the main process ended with %d", code)
	}

	stop(t, running, connected)

	running, connected, _ = start(t, spec.Disks[2].Path)
	connected.expect(`"started\n" "" 0 <nil>`, "", "exec", command("ls", "started"))
	stop(t, running, connected)
}

// The guest has the certificates of another boot.
//
//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestWrongCertificate(t *testing.T) {
	spec, _ := machine(t, "")
	_, other := machine(t, "")
	running, began := boot(t, spec, new(bytes.Buffer)), time.Now()

	_, err := connect(t, running.Guest(), other)
	if err == nil || !strings.Contains(err.Error(), "refused each other's certificates") ||
		time.Since(began) > refusalLimit {
		t.Errorf("got %v after %v", err, time.Since(began))
	}
}

// The guest powers itself off once its session is over.
//
//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestClosedSession(t *testing.T) {
	running, connected, _ := start(t, "")
	began := time.Now()

	connected.Close()
	ends(t, running, workload.VMExit{Status: 0, Reason: workload.VMStopped})

	if took := time.Since(began); took > powerOffLimit {
		t.Errorf("it took %v", took)
	}
}

//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestDestroy(t *testing.T) {
	running, _, _ := start(t, "")
	began := time.Now()

	destroy(t, running)
	ends(t, running, workload.VMExit{Status: 0, Reason: workload.VMDestroyed})
	t.Logf("destroy to the VM's end: %v", time.Since(began))
}

// Nobody has told this guest that its scratch disk is empty, so it looks for data
// itself, and stops before it formats a disk that has some. The console of this
// failed start says why.
//
//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestScratchWithData(t *testing.T) {
	spec, _ := machine(t, "")
	spec.CommandLine = strings.Replace(spec.CommandLine, newScratch, "", 1)

	const last = scratchSize - 1<<19

	disk, err := os.OpenFile(spec.Disks[1].Path, os.O_RDWR, 0)
	if err != nil || disk == nil {
		panic(fmt.Sprint("open the scratch disk: ", err))
	}

	defer func() { _ = disk.Close() }()

	_, err = disk.WriteAt([]byte("x"), last)
	if err != nil {
		t.Fatal(err)
	}

	var console bytes.Buffer

	running := boot(t, spec, &console)

	// The VM restarts whenever its init fails, so it never ends by itself. An
	// ordinary guest dials in within a second, or a few on a busy Mac.
	time.AfterFunc(refusalWait, func() { _ = running.Guest().Close() })

	conn, err := running.Guest().Accept()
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

	destroy(t, running) // The console is whole after this.

	if !strings.Contains(console.String(), "scratch is not blank") {
		t.Errorf("the console doesn't say why: %q", console.String())
	}
}

// hypervisor finds the process in which macOS runs the VM that holds disk. Other
// VMs on this Mac don't hold it.
func hypervisor(t *testing.T, disk string) int {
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
	running, _, spec := start(t, "")
	pid := hypervisor(t, spec.Disks[1].Path)
	began := time.Now()

	err := unix.Kill(pid, unix.SIGKILL)
	if err != nil {
		t.Fatal(err)
	}

	ends(t, running, workload.VMExit{Status: -1, Reason: workload.VMFailed})
	t.Logf("kill to the VM's end: %v", time.Since(began))
	destroy(t, running)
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
	spec, config := machine(t, "")
	signed, err := os.ReadFile(spec.Initrd)
	_, another, anotherErr := guestconn.New()
	_, end, _ := bytes.Cut(signed, []byte("guestconn/client.key\x00"))
	own, _ := pem.Decode(bytes.TrimLeft(end, "\x00"))
	written, _ := pem.Decode(another.ClientKey)

	if own == nil || written == nil {
		panic(fmt.Sprint("read the keys: ", errors.Join(err, anotherErr)))
	}

	running, connected := launch(t, spec, config)

	_, err = os.Stat(spec.Initrd)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the host's initramfs after the sign-in: %v", err)
	}

	connected.expect(`"" "" 0 <nil>`, string(another.ClientKey)+string(written.Bytes), "exec",
		command("sh", "-c", "tee /workspace/key >/tmp/key"))
	stop(t, running, connected)

	for _, disk := range spec.Disks[1:3] {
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

	running, connected, _ := start(t, "")
	connected.expect(`"connected 0, connection reset by peer\n" "" 0 <nil>`, string(helper), "exec",
		command("sh", "-c", "cat >/tmp/dial && chmod +x /tmp/dial && /tmp/dial"))
	connected.expect(`"works\n" "" 0 <nil>`, "", "exec", command("echo", "works"))
	stop(t, running, connected)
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

	return r.Hash.Write(data) //nolint:wrapcheck // It never fails.
}

// The first pause holds up the command, because the guest keeps at most 16 MiB of
// its output. The command has ended long before the second one is over.
//
//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestSlowReader(t *testing.T) {
	const size = 30<<20 + 8<<10

	running, connected, _ := start(t, "")

	stream, err := connected.call("exec", command("sh", "-c",
		fmt.Sprintf("head -c %d /dev/urandom | tee sent; exit 7", size)))
	if err != nil || stream == nil {
		panic(fmt.Sprint("start the command: ", err))
	}

	reader := &slowReader{Hash: sha256.New(), got: 0, pauses: []int{1 << 20, size - 8<<10}}

	code, err := stream.Copy(reader, os.Stderr)
	if err != nil || code != 7 || reader.got != size || len(reader.pauses) != 0 {
		t.Errorf("got %d of %d bytes, exit code %d, %v", reader.got, size, code, err)
	}

	connected.expect(fmt.Sprintf(`"%x  -\n" "" 0 <nil>`, reader.Sum(nil)), "", "exec",
		command("sh", "-c", "sha256sum <sent"))
	stop(t, running, connected)
}

// macOS runs a VM in a process of its own. That one ends with the process that
// started the VM, which is this test again, in a child.
//
//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestKilledStarter(t *testing.T) {
	if os.Getenv(starter) != "" {
		_, _, spec := start(t, "")
		_, _ = fmt.Println("disk", spec.Disks[1].Path) // The parent reads it.

		time.Sleep(bootLimit)

		return
	}

	//nolint:gosec // This test binary.
	child := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestKilledStarter$")
	child.Env, child.Stderr = append(os.Environ(), starter+"=1"), os.Stderr

	out, err := child.StdoutPipe()
	if err == nil {
		err = child.Start()
	}

	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = child.Wait() }()
	defer func() { _ = child.Process.Kill() }()

	line, err := bufio.NewReader(out).ReadString('\n')

	disk, found := strings.CutPrefix(strings.TrimSpace(line), "disk ")
	if !found {
		t.Fatalf("the child started no VM: %q, %v", line, err)
	}

	pid, began := hypervisor(t, disk), time.Now()

	err = child.Process.Kill()
	for err == nil && time.Since(began) < powerOffLimit {
		time.Sleep(time.Millisecond)

		err = unix.Kill(pid, 0) // It only asks whether the process is there.
	}

	if !errors.Is(err, unix.ESRCH) {
		t.Fatalf("the VM's process after %v: %v", time.Since(began), err)
	}

	t.Logf("kill to the end of the VM's process: %v", time.Since(began))
}

// Four VMs started in the same second must all sign in, run a command, and stop
// cleanly within bootLimit. It starts four VMs at once and must run alone.
func TestConcurrentBoot(t *testing.T) {
	const count = 4

	specs := make([]workload.Machine, count)
	configs := make([]supervisor.Config, count)

	for i := range count {
		specs[i], configs[i] = machine(t, "")
	}

	start := make(chan struct{})

	var ready, done sync.WaitGroup
	ready.Add(count)

	errs := make([]error, count)

	for i := range count {
		done.Go(func() {
			ready.Done()
			<-start
			errs[i] = runConcurrentVM(t, specs[i], configs[i])
		})
	}

	ready.Wait()
	close(start)
	done.Wait()

	for i, err := range errs {
		if err != nil {
			t.Errorf("vm %d: %v", i, err)
		}
	}
}

func runConcurrentVM(t *testing.T, spec workload.Machine, config supervisor.Config) error {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), bootLimit)
	defer cancel()

	began := time.Now()
	running := boot(t, spec, new(bytes.Buffer))

	config.Exited = func(int) {}

	if !config.Create.Hold {
		config.OnAttach = func() bool { return true }
	}

	connected, err := supervisor.Start(ctx, running.Guest(), config)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer connected.Close()

	router, err := control.NewRouter(connected, slog.Default())
	if err != nil {
		return fmt.Errorf("router: %w", err)
	}

	t.Logf("start to the guest's container: %v", time.Since(began))

	err = runEcho(ctx, router)
	if err != nil {
		return err
	}

	err = connected.Save(ctx)
	if err != nil {
		return fmt.Errorf("save: %w", err)
	}

	select {
	case exit := <-running.Exited():
		want := workload.VMExit{Status: 0, Reason: workload.VMStopped}
		if exit != want {
			return fmt.Errorf("exit = %+v, want %+v", exit, want)
		}
	case <-ctx.Done():
		return fmt.Errorf("wait for exit: %w", ctx.Err())
	}

	if conn, acceptErr := running.Guest().Accept(); !errors.Is(acceptErr, net.ErrClosed) {
		if conn != nil {
			_ = conn.Close()
		}

		return fmt.Errorf("accept after the VM's end: %v, want %w", acceptErr, net.ErrClosed)
	}

	t.Logf("total boot, command, and save: %v", time.Since(began))

	return nil
}

func runEcho(ctx context.Context, router *control.Router) error {
	near, far := net.Pipe()
	served := make(chan struct{})

	go func() {
		defer close(served)

		router.Serve(ctx, far)
	}()

	err := control.Call(ctx, near, "exec", command("echo", "ok"), nil)
	if err != nil {
		_ = near.Close()
		<-served

		return fmt.Errorf("exec echo ok: %w", err)
	}

	stream := control.NewStream(near)

	var out, errs strings.Builder

	_ = stream.CloseWrite()
	code, err := stream.Copy(&out, &errs)
	_ = stream.Close()
	<-served

	if err != nil {
		return fmt.Errorf("echo ok: %w", err)
	}

	if code != 0 || out.String() != "ok\n" || errs.String() != "" {
		return fmt.Errorf("echo ok: stdout %q stderr %q code %d",
			out.String(), errs.String(), code)
	}

	return nil
}
