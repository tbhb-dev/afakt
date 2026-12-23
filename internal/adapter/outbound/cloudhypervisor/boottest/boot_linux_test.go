// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

// Package boottest_test boots the published guest with a real Cloud Hypervisor.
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

	"go.tbhb.dev/afakt/internal/adapter/outbound/cloudhypervisor"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// The limits keep a stuck run inside Bazel's five minutes, with the console.
const (
	fetchLimit = 90 * time.Second
	vmLimit    = 45 * time.Second // One VM, from its start to its end.
	endLimit   = 10 * time.Second

	memory      = 1 << 30
	scratchSize = 1 << 29
	workSize    = 1 << 28

	// The settings of the process that the last case kills.
	starterDir    = "AFAKT_TEST_STARTER"
	starterImages = "AFAKT_TEST_IMAGES"
)

// The errortype analyzer needs this to know how unix.Errno is used.
var _ error = unix.Errno(0)

//go:embed images.txt
var pinned embed.FS

// published is a folder with the kernel, initrd and base of the VM, and the
// layout of the image that the guest pulls.
type published struct {
	dir, image string
}

func (p published) layout() string { return filepath.Join(p.dir, "oci") }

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

// fetch gets the pinned images from their registry.
func fetch(t *testing.T) published {
	t.Helper()

	list, err := pinned.ReadFile("images.txt")
	if err != nil {
		t.Fatal(err)
	}

	refs := make([]string, 0, 2)

	for line := range strings.Lines(string(list)) {
		if !strings.HasPrefix(line, "#") {
			refs = append(refs, strings.TrimSpace(line))
		}
	}

	if len(refs) != 2 {
		t.Fatalf("images.txt names %d images, not 2", len(refs))
	}

	got := published{dir: testDir(t), image: ""}

	var fetcher vmimage.Fetcher

	fetcher.Cache = filepath.Join(got.dir, "cache")

	ctx, cancel := context.WithTimeout(t.Context(), fetchLimit)
	defer cancel()

	_, err = fetcher.Archive(ctx, refs[0], "amd64", got.dir)
	if err != nil {
		fetchFailed(t, refs[0], err)
	}

	digest, err := fetcher.Image(ctx, refs[1], "amd64", got.layout())
	if err != nil {
		fetchFailed(t, refs[1], err)
	}

	got.image = "alpine@" + digest

	return got
}

// fetchFailed ends the test. For a pin that the registry no longer has, it says
// how to pin a newer image.
func fetchFailed(t *testing.T, reference string, err error) {
	t.Helper()

	if !errors.Is(err, errdef.ErrNotFound) {
		t.Fatal(err)
	}

	repository, _, _ := strings.Cut(reference, "@")
	platform := ""

	// base-alpine is pinned by its amd64 manifest, and latest names the index.
	if strings.HasSuffix(repository, "/afakt-base-alpine") {
		platform = "--platform linux/amd64 "
	}

	t.Fatalf("the registry no longer has the pinned image %s: %v\n"+
		"Run `oras resolve %s%s:latest` and put the digest that it prints in "+
		"internal/adapter/outbound/cloudhypervisor/boottest/images.txt.",
		reference, err, platform, repository)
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

// machine names the published files and makes fresh disks in dir.
func machine(t *testing.T, images published, dir string) workload.Machine {
	t.Helper()

	base := filepath.Join(images.dir, "base")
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

	return workload.Machine{
		Kernel: filepath.Join(images.dir, "kernel"), Initrd: filepath.Join(images.dir, "initrd"),
		CommandLine: fmt.Sprintf("panic=1 afakt.base=%d afakt.scratch=%d afakt.work=%d",
			info.Size(), scratchSize, workSize),
		VCPUs: 2, MemoryBytes: memory, GuestPort: guestPort,
		Disks: []workload.Disk{
			{Name: "base", Path: base, ReadOnly: true},
			{Name: "scratch", Path: scratch, ReadOnly: false},
			{Name: "work", Path: work, ReadOnly: false},
		},
	}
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

// boot starts a VM in dir and returns once its guest has answered. A test that
// fails prints the guest's console. A VM that lasts too long is destroyed,
// which fails whatever still waits for the guest.
//
//nolint:ireturn // The driver returns the VM port.
func boot(t *testing.T, images published, dir string) (port.VM, guest) {
	t.Helper()

	driver := cloudhypervisor.New(
		input(t, "AFAKT_CLOUD_HYPERVISOR"), input(t, "AFAKT_LAUNCHER"), dir,
	)

	running, err := driver.Start(t.Context(), machine(t, images, dir))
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

	return running, connect(t, running.Guest(), images)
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

func runAndShutdown(t *testing.T, images published) {
	t.Helper()

	dir := testDir(t)
	began := time.Now()
	running, connected := boot(t, images, dir)

	t.Logf("start to the guest's first answer: %v", time.Since(began))
	began = time.Now()

	release := connected.run(t, images.image, "uname", "-r")
	if !strings.HasSuffix(release, "-afakt-virtio-amd64") {
		t.Fatalf("uname -r = %q", release)
	}

	t.Logf("image and command: %v, guest kernel %s", time.Since(began), release)
	began = time.Now()

	err := connected.shutdown()
	if err != nil {
		t.Fatal(err)
	}

	exit(t, running, workload.VMStopped)
	t.Logf("shutdown to the VM's end: %v", time.Since(began))
	noSockets(t, dir)
}

func destroyRunning(t *testing.T, images published) {
	t.Helper()

	dir := testDir(t)
	running, _ := boot(t, images, dir)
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

	boot(t, published{dir: os.Getenv(starterImages), image: ""}, dir)

	_, err := fmt.Println("ready") // The parent reads it.
	if err != nil {
		t.Fatal(err)
	}

	time.Sleep(vmLimit)
}

func killStarter(t *testing.T, images published) {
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
		run  func(*testing.T, published)
	}{
		{"run and shut down", runAndShutdown},
		{"destroy", destroyRunning},
		{"starter killed", killStarter},
	} {
		t.Run(test.name, func(t *testing.T) { test.run(t, images) })
	}
}
