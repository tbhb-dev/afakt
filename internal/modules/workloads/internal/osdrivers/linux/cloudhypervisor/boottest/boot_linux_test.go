// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

// Package boottest_test boots a guest with a real Cloud Hypervisor: the one that
// afakt pins, or the one in the amd64 VM archive that AFAKT_VM_BASE names.
package boottest_test

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
	"oras.land/oras-go/v2/errdef"
	"oras.land/oras-go/v2/registry/remote"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/bootfiles"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/imagedisk"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/supervisor/boottest"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmimage"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/linux/cloudhypervisor"
)

const (
	guestPort  = 29174 // The port that the guest dials.
	fetchLimit = 90 * time.Second

	memory      = 1 << 30
	scratchSize = 1 << 29
	workSize    = 1 << 28

	// vmBase, when set, is the absolute path of the VM archive to boot.
	vmBase = "AFAKT_VM_BASE"

	// The files that pin the images.
	vmPins    = "internal/modules/workloads/internal/adapters/vmimage/images.txt"
	alpinePin = "internal/modules/workloads/internal/osdrivers/linux/cloudhypervisor/boottest/images.txt"

	// fetchedImages tells the process that a case kills where the images are.
	fetchedImages = "AFAKT_TEST_IMAGES"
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

	if dir := os.Getenv(fetchedImages); dir != "" {
		return fetched(t, dir)
	}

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

	dir := testDir(t, "/tmp")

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

	err := os.WriteFile(path, nil, 0o600)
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
	t *testing.T, images guestImages, dir, work string, command ...string,
) (workloads.Machine, boottest.Config) {
	t.Helper()

	base, signed := filepath.Join(images.dir, "base"), filepath.Join(dir, "initrd.signed")
	scratch, firstBoot := filepath.Join(dir, "scratch"), ""
	sparse(t, scratch, scratchSize)

	if work == "" {
		work, firstBoot = filepath.Join(dir, "workspace"), vmprovider.FirstBoot
		sparse(t, work, workSize)
	}

	info, err := os.Stat(base)
	if err != nil || info == nil {
		// A panic, because nilaway doesn't know that t.Fatal ends the test.
		panic(fmt.Sprint("measure the base disk: ", err))
	}

	host, credentials, err := bootfiles.New("workload_01boottest")
	if err == nil {
		err = credentials.WriteInitrd(filepath.Join(images.dir, "initrd"), signed)
	}

	if err != nil {
		t.Fatal(err)
	}

	config := boottest.Config{
		Host: host, Create: images.disk.Container(command),
		SignedIn: func() {
			err := bootfiles.DiscardInitrd(signed)

			link, linkErr := os.Stat(filepath.Join(dir, "ro", "initrd")) // The driver's.
			if err != nil || linkErr != nil || link.Size() != 0 {
				t.Errorf("the initrd at the sign-in: %v, its link: %+v, %v", err, link, linkErr)
			}
		},
	}

	return workloads.Machine{
		Kernel: filepath.Join(images.dir, "kernel"), Initrd: signed,
		CommandLine: fmt.Sprintf("panic=1 afakt.base=%d afakt.scratch=%d afakt.work=%d",
			info.Size(), scratchSize, workSize) + firstBoot,
		VCPUs: 2, MemoryBytes: memory, GuestPort: guestPort,
		Disks: []workloads.Disk{
			{Name: "work", Path: work, ReadOnly: false},
			{Name: "base", Path: base, ReadOnly: true},
			{Name: "scratch", Path: scratch, ReadOnly: false},
			{Name: "image", Path: images.disk.Disk, ReadOnly: true},
		},
	}, config
}

// setup is a machine in a new folder, with the driver that starts it. The images'
// folder has that of a process that gets killed too, so its parent removes it.
func (images guestImages) setup(t *testing.T, work string, command ...string) boottest.Boot {
	t.Helper()

	dir := testDir(t, images.dir)
	spec, config := machine(t, images, dir, work, command...)

	t.Cleanup(func() { noSockets(t, dir) }) // The VM has ended by then.

	return boottest.Boot{
		Driver: cloudhypervisor.New(
			input(t, "AFAKT_CLOUD_HYPERVISOR"), input(t, "AFAKT_LAUNCHER"), dir,
		),
		Machine: spec, Config: config, Crashes: false,
		Console: func() string {
			data, _ := os.ReadFile(filepath.Join(dir, "console")) //nolint:gosec // Ours.

			return string(data)
		},
	}
}

// testDir has a short path, because Unix socket paths are limited.
func testDir(t *testing.T, parent string) string {
	t.Helper()

	dir, err := os.MkdirTemp(parent, "ch-boot") //nolint:usetesting // t.TempDir is too long.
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
func hold(t *testing.T, pid int, _ string) func(limit time.Duration) {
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

	return func(limit time.Duration) { ended(t, held, limit) }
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

// It counts this process's children, so nothing runs beside it.
func TestBoot(t *testing.T) {
	images := fetch(t)

	t.Setenv(fetchedImages, images.dir)
	boottest.Run(t, boottest.System{Boot: images.setup, Hold: hold, Kernel: "virtio-amd64"})
}
