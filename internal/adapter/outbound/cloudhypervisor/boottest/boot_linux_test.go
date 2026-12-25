// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

// Package boottest_test boots a guest with a real Cloud Hypervisor: the one that
// afakt pins, or the one in the amd64 VM archive that AFAKT_VM_BASE names.
package boottest_test

import (
	"bufio"
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
	"oras.land/oras-go/v2/errdef"
	"oras.land/oras-go/v2/registry/remote"

	"go.tbhb.dev/afakt/internal/adapter/outbound/cloudhypervisor"
	"go.tbhb.dev/afakt/internal/adapter/outbound/imagedisk"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/guestconn"
)

// The limits keep a stuck run inside Bazel's five minutes, with the console.
const (
	fetchLimit = 90 * time.Second
	vmLimit    = 30 * time.Second // One VM, from its start to its end.
	endLimit   = 10 * time.Second

	memory      = 1 << 30
	scratchSize = 1 << 29
	workSize    = 1 << 28

	// vmBase, when set, is the absolute path of the VM archive to boot.
	vmBase = "AFAKT_VM_BASE"

	// The files that pin the images.
	vmPins    = "internal/adapter/outbound/vmimage/images.txt"
	alpinePin = "internal/adapter/outbound/cloudhypervisor/boottest/images.txt"

	// The settings of the process that the last case kills.
	starterDir    = "AFAKT_TEST_STARTER"
	starterImages = "AFAKT_TEST_IMAGES"
)

// The errortype analyzer needs this to know how unix.Errno is used.
var _ error = unix.Errno(0)

//go:embed images.txt
var pinned embed.FS

// guestImages is a folder with the kernel, initrd and base of the VM, and the
// workload's image as a disk.
type guestImages struct {
	dir  string
	disk imagedisk.Image
}

// input reads a setting that names a path. A missing one fails the test.
func input(t *testing.T, name string) string {
	t.Helper()

	value := os.Getenv(name)
	if value == "" {
		t.Fatalf("set %s", name)
	}

	path, err := filepath.Abs(value)
	if err != nil {
		t.Fatal(err)
	}

	return path
}

// fetch gets the images from their registry. A supplied VM archive takes the
// place of the pinned one, which it then never fetches.
func fetch(t *testing.T) guestImages {
	t.Helper()

	list, err := pinned.ReadFile("images.txt")
	if err != nil {
		t.Fatal(err)
	}

	var alpine string

	for line := range strings.Lines(string(list)) {
		if !strings.HasPrefix(line, "#") {
			alpine = strings.TrimSpace(line)
		}
	}

	dir := testDir(t)

	var fetcher vmimage.Fetcher

	fetcher.Cache = filepath.Join(dir, "cache")

	ctx, cancel := context.WithTimeout(t.Context(), fetchLimit)
	defer cancel()

	guestFiles(ctx, t, fetcher, dir)

	_, err = fetcher.Image(ctx, alpine, "amd64", filepath.Join(dir, "oci"))
	if err != nil {
		fetchFailed(t, alpine, alpinePin, err)
	}

	return fetched(t, dir)
}

// fetched describes the images that fetch put into dir. It makes the disk of the
// workload's image from its layout, unless dir has it.
func fetched(t *testing.T, dir string) guestImages {
	t.Helper()

	var disk imagedisk.Image

	cache, err := imagedisk.Open(filepath.Join(dir, "images"))
	if err == nil {
		disk, err = cache.Image(t.Context(), filepath.Join(dir, "oci"), "amd64", "")
	}

	if err != nil {
		t.Fatal(err)
	}

	return guestImages{dir: dir, disk: disk}
}

// guestFiles puts the VM's kernel, initrd and base into dir: those of the
// supplied archive, or of the pinned one.
func guestFiles(ctx context.Context, t *testing.T, fetcher vmimage.Fetcher, dir string) {
	t.Helper()

	archive, supplied := os.LookupEnv(vmBase)

	switch {
	case !supplied:
		pin := vmPin(t, "amd64")

		_, _, err := fetcher.Archive(ctx, pin, "amd64", dir)
		if err != nil {
			fetchFailed(t, pin, vmPins, err)
		}
	case !filepath.IsAbs(archive):
		t.Fatalf("%s isn't an absolute path: %q", vmBase, archive)
	default:
		t.Logf("booting the VM archive %s", archive)

		err := vmimage.Unpack(archive, "amd64", dir)
		if err != nil {
			t.Fatalf("%s: %v", vmBase, err)
		}
	}
}

func vmPin(t *testing.T, arch string) string {
	t.Helper()

	pin, err := vmimage.Pinned(arch)
	if err != nil {
		t.Fatal(err)
	}

	return pin
}

// fetchFailed ends the test. For a pin that the registry no longer has, it says
// which file needs a newer one.
func fetchFailed(t *testing.T, reference, file string, err error) {
	t.Helper()

	if !errors.Is(err, errdef.ErrNotFound) {
		t.Fatal(err)
	}

	t.Fatalf("the registry no longer has the pinned image %s: %v\nPin a newer one in %s.",
		reference, err, file)
}

// TestArm64Pin asks the registry for the VM image that a Mac boots. Nothing else
// in a pull request notices that it's gone.
func TestArm64Pin(t *testing.T) {
	t.Parallel()

	pin := vmPin(t, "arm64")

	repo, err := remote.NewRepository(pin)
	if err != nil || repo == nil {
		// A panic, because nilaway doesn't know that t.Fatal ends the test.
		panic(fmt.Sprint("the pin: ", err))
	}

	ctx, cancel := context.WithTimeout(t.Context(), fetchLimit)
	defer cancel()

	_, err = repo.Resolve(ctx, repo.Reference.Reference)
	if err != nil {
		fetchFailed(t, pin, vmPins, err)
	}
}

func sparse(t *testing.T, path string, size int64) {
	t.Helper()

	err := os.WriteFile(path, nil, 0o600) //nolint:gosec // The test's own folder.
	if err == nil {
		err = os.Truncate(path, size)
	}

	if err != nil {
		t.Fatal(err)
	}
}

// machine names the guest's files, and makes fresh disks in dir and an initrd
// that has the certificates of this boot. The driver links to all of them, so dir
// is on their file system.
func machine(
	t *testing.T, images guestImages, dir string,
) (workload.Machine, supervisor.Config) {
	t.Helper()

	base, signed := filepath.Join(images.dir, "base"), filepath.Join(dir, "initrd.signed")
	scratch, work := filepath.Join(dir, "scratch"), filepath.Join(dir, "workspace")
	sparse(t, scratch, scratchSize)
	sparse(t, work, workSize)

	//nolint:gosec // A file in the test's own folder.
	output, err := exec.CommandContext(t.Context(), "/usr/sbin/mkfs.ext4", "-qF", work).
		CombinedOutput()
	if err != nil {
		t.Fatalf("mkfs.ext4: %s: %v", output, err)
	}

	info, err := os.Stat(base)
	if err != nil || info == nil {
		// A panic, because nilaway doesn't know that t.Fatal ends the test.
		panic(fmt.Sprint("measure the base disk: ", err))
	}

	host, credentials, err := guestconn.New()
	if err == nil {
		err = credentials.WriteInitrd(filepath.Join(images.dir, "initrd"), signed)
	}

	if err != nil {
		t.Fatal(err)
	}

	//nolint:exhaustruct_v5 // The container has no main process to wait for.
	config := supervisor.Config{
		Host: host, Create: images.disk.Container(nil), Exited: func(int) {},
		SignedIn: func() {
			err := guestconn.DiscardInitrd(signed)
			if err != nil {
				t.Error(err)
			}
		},
	}

	return workload.Machine{
		Kernel: filepath.Join(images.dir, "kernel"), Initrd: signed,
		CommandLine: fmt.Sprintf("panic=1 afakt.base=%d afakt.scratch=%d afakt.work=%d",
			info.Size(), scratchSize, workSize),
		VCPUs: 2, MemoryBytes: memory, GuestPort: guestPort,
		Disks: []workload.Disk{
			{Name: "base", Path: base, ReadOnly: true},
			{Name: "scratch", Path: scratch, ReadOnly: false},
			{Name: "work", Path: work, ReadOnly: false},
			{Name: "image", Path: images.disk.Disk, ReadOnly: true},
		},
	}, config
}

// testDir has a short path, because Unix socket paths are limited.
func testDir(t *testing.T) string {
	t.Helper()

	dir, err := os.MkdirTemp("/tmp", "ch-boot") //nolint:usetesting // t.TempDir is too long.
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	return dir
}

func noSockets(t *testing.T, dir string) {
	t.Helper()

	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("walk: %w", err)
		}

		if entry.Type()&fs.ModeSocket != 0 {
			t.Errorf("socket left: %s", path)
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func logConsole(t *testing.T, dir string) {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(dir, "console")) //nolint:gosec // Ours.
	t.Logf("console (%v):\n%s", err, data)
}

func destroy(running port.VM) error {
	ctx, cancel := context.WithTimeout(context.Background(), endLimit)
	defer cancel()

	err := running.Destroy(ctx)
	if err != nil {
		return fmt.Errorf("end the VM: %w", err)
	}

	return nil
}

// boot starts a VM in dir. A test that fails prints the guest's console. A VM that
// lasts too long is destroyed, which fails whatever still waits for the guest.
//
//nolint:ireturn // The driver returns the VM port.
func boot(t *testing.T, spec workload.Machine, dir string) port.VM {
	t.Helper()

	driver := cloudhypervisor.New(
		input(t, "AFAKT_CLOUD_HYPERVISOR"), input(t, "AFAKT_LAUNCHER"), dir,
	)

	running, err := driver.Start(t.Context(), spec)
	if err != nil || running == nil {
		logConsole(t, dir)
		// A panic, because nilaway doesn't know that t.Fatal ends the test.
		panic(fmt.Sprint("start: ", err))
	}

	watchdog := time.AfterFunc(vmLimit, func() {
		t.Errorf("the VM lasted more than %v: %v", vmLimit, destroy(running))
	})

	t.Cleanup(func() {
		watchdog.Stop()

		err := destroy(running)
		if err != nil {
			t.Error(err)
		}

		if t.Failed() {
			logConsole(t, dir)
		}
	})

	return running
}

// start boots a VM in dir, signs its guest in, and has it make the container.
//
//nolint:ireturn // The driver returns the VM port.
func start(t *testing.T, images guestImages, dir string) (port.VM, guest) {
	t.Helper()

	spec, config := machine(t, images, dir)
	running := boot(t, spec, dir)

	connected, err := connect(t, running.Guest(), config)
	if err != nil {
		t.Fatal(err)
	}

	return running, connected
}

// processes lists the running descendants of pid.
func processes(pid int) []int {
	lists, _ := filepath.Glob(fmt.Sprintf("/proc/%d/task/*/children", pid))

	var found []int

	for _, list := range lists {
		data, _ := os.ReadFile(list) //nolint:gosec // A proc file.
		for field := range strings.FieldsSeq(string(data)) {
			child, err := strconv.Atoi(field)
			if err == nil {
				found = append(append(found, child), processes(child)...)
			}
		}
	}

	return found
}

// hold opens a pidfd for each process of the VM below pid, which stays valid if
// an ID is reused. There are at least bubblewrap, the first process of its
// namespace and Cloud Hypervisor.
func hold(t *testing.T, pid int) []unix.PollFd {
	t.Helper()

	pids := processes(pid)
	if len(pids) < 3 {
		t.Fatalf("the VM has %d processes", len(pids))
	}

	held := make([]unix.PollFd, 0, len(pids))

	for _, child := range pids {
		pidfd, err := unix.PidfdOpen(child, 0)
		if err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() { _ = unix.Close(pidfd) })
		//nolint:gosec // A descriptor fits in 32 bits.
		held = append(held, unix.PollFd{Fd: int32(pidfd), Events: unix.POLLIN, Revents: 0})
	}

	return held
}

// ended waits up to limit for every held process to exit.
func ended(t *testing.T, held []unix.PollFd, limit time.Duration) {
	t.Helper()

	deadline := time.Now().Add(limit)

	for next := 0; next < len(held); {
		count, err := unix.Poll(held[next:next+1], int(max(0, time.Until(deadline).Milliseconds())))

		switch {
		case errors.Is(err, unix.EINTR):
		case err != nil || count != 1:
			t.Fatalf("a process of the VM still runs after %v: %v", limit, err)
		default:
			next++
		}
	}
}

// exit checks how the VM reports its end.
func exit(t *testing.T, running port.VM, want workload.VMExitReason) {
	t.Helper()

	select {
	case got := <-running.Exited():
		if got.Reason != want || (want == workload.VMStopped && got.Status != 0) {
			t.Fatalf("exit = %+v", got)
		}
	case <-time.After(endLimit):
		t.Fatal("the VM didn't end")
	}
}

func runAndShutdown(t *testing.T, images guestImages) {
	t.Helper()

	dir := testDir(t)
	began := time.Now()
	running, connected := start(t, images, dir)

	t.Logf("start to the guest's container: %v", time.Since(began))

	// The key is gone under both names: the test's own, and the driver's link.
	_, err := os.Lstat(filepath.Join(dir, "initrd.signed"))

	link, linkErr := os.Stat(filepath.Join(dir, "ro", "initrd"))
	if !errors.Is(err, fs.ErrNotExist) || linkErr != nil || link.Size() != 0 {
		t.Errorf("the initrd after the sign-in: %v, its link: %+v, %v", err, link, linkErr)
	}

	began = time.Now()
	output, code := connected.run(t, "abc", "sh", "-c", "id -u; uname -r; cat; exit 7")

	lines := strings.Split(output, "\n")
	if code != 7 || len(lines) != 3 || lines[0] != "1000" ||
		!strings.HasSuffix(lines[1], "-afakt-virtio-amd64") || lines[2] != "abc" {
		t.Fatalf("the command ended with %d and printed %q", code, output)
	}

	t.Logf("command: %v, user %s, guest kernel %s", time.Since(began), lines[0], lines[1])
	began = time.Now()

	err = connected.Save(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	exit(t, running, workload.VMStopped)
	t.Logf("save to the VM's end: %v", time.Since(began))
	noSockets(t, dir)
}

// The guest has the certificates of another boot.
func wrongCertificate(t *testing.T, images guestImages) {
	t.Helper()

	dir := testDir(t)
	spec, config := machine(t, images, dir)

	host, _, err := guestconn.New()
	if err != nil {
		t.Fatal(err)
	}

	config.Host = host
	config.SignedIn = func() { t.Error("the guest signed in") }
	began := time.Now()

	_, err = connect(t, boot(t, spec, dir).Guest(), config)
	if err == nil || !strings.Contains(err.Error(), "refused each other's certificates") {
		t.Errorf("start with another boot's certificate: %v", err)
	}

	t.Logf("start to the refusal: %v", time.Since(began))
}

// The guest powers itself off once its session is over.
func closeSession(t *testing.T, images guestImages) {
	t.Helper()

	running, connected := start(t, images, testDir(t))
	began := time.Now()

	connected.Close()
	exit(t, running, workload.VMStopped)
	t.Logf("close to the VM's end: %v", time.Since(began))
}

func destroyRunning(t *testing.T, images guestImages) {
	t.Helper()

	dir := testDir(t)
	running, _ := start(t, images, dir)
	held := hold(t, os.Getpid())
	began := time.Now()

	err := destroy(running)
	if err != nil {
		t.Fatal(err)
	}

	// Destroy has ended the VM. The second covers the last process's exit.
	ended(t, held, time.Second)
	t.Logf("destroy: %v", time.Since(began))
	exit(t, running, workload.VMDestroyed)
	noSockets(t, dir)
}

// TestStarter is the process that the last case of TestBoot kills.
//
//nolint:paralleltest // It only runs alone in its own process.
func TestStarter(t *testing.T) {
	dir := os.Getenv(starterDir)
	if dir == "" {
		return
	}

	start(t, fetched(t, os.Getenv(starterImages)), dir)

	_, err := fmt.Println("ready") // The parent reads it.
	if err != nil {
		t.Fatal(err)
	}

	time.Sleep(vmLimit)
}

func killStarter(t *testing.T, images guestImages) {
	t.Helper()

	dir := testDir(t)

	ctx, cancel := context.WithTimeout(t.Context(), vmLimit)
	defer cancel()

	//nolint:gosec // This test binary.
	child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestStarter$", "-test.v")

	child.Env = append(os.Environ(), starterDir+"="+dir, starterImages+"="+images.dir)
	child.Stderr = os.Stderr

	out, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}

	err = child.Start()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = child.Process.Kill()
		_ = child.Wait()

		if t.Failed() {
			logConsole(t, dir)
		}
	})

	lines := bufio.NewScanner(out)
	for lines.Scan() && lines.Text() != "ready" {
		t.Log("starter: " + lines.Text())
	}

	if lines.Text() != "ready" {
		t.Fatalf("the starter didn't boot: %v", lines.Err())
	}

	held := hold(t, child.Process.Pid)
	began := time.Now()

	err = child.Process.Kill()
	if err != nil {
		t.Fatal(err)
	}

	ended(t, held, endLimit)
	t.Logf("kill of the starter to every process gone: %v", time.Since(began))
}

//nolint:paralleltest // It logs times, and counts this process's children.
func TestBoot(t *testing.T) {
	images := fetch(t)

	for _, test := range []struct {
		name string
		run  func(*testing.T, guestImages)
	}{
		{"run and shut down", runAndShutdown},
		{"another boot's certificate", wrongCertificate},
		{"close", closeSession},
		{"destroy", destroyRunning},
		{"starter killed", killStarter},
	} {
		t.Run(test.name, func(t *testing.T) { test.run(t, images) })
	}
}
