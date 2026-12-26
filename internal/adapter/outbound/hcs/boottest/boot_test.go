// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build windows

// Package boottest_test boots the published guest for Hyper-V through the hcs
// driver. Run it by hand on Windows, as an account in Hyper-V Administrators.
// AFAKT_VM_BASE names a folder with what these commands put into it, on a system
// with oras and mkfs.ext4:
//
//	oras pull ghcr.io/tbhb-dev/afakt-vm-base-hyperv-amd64:latest
//	tar -xf hyperv-amd64.tar
//	oras copy --platform linux/amd64 --to-oci-layout \
//	  ghcr.io/tbhb-dev/afakt-base-alpine:latest oci:latest
//	truncate -s 256M workspace.ext4 && mkfs.ext4 -qF workspace.ext4
//
// Build the test with this command, which prints the program's path, and copy it
// to Windows:
//
//	bazelisk build --platforms=@rules_go//go/toolchain:windows_amd64 \
//	  //internal/adapter/outbound/hcs/boottest:boottest_test
//
// Then run it with -test.v. TEMP needs 6 GB. The test fails without its folder,
// and never skips.
package boottest_test

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/adapter/outbound/cow"
	"go.tbhb.dev/afakt/internal/adapter/outbound/hcs"
	"go.tbhb.dev/afakt/internal/adapter/outbound/imagedisk"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/guestconn"
)

const (
	bootLimit = time.Minute

	memory       = 2 << 30
	scratchSize  = 2 << 30
	guestPort    = 29173 // The port that the published guest dials.
	sectorSize   = 512
	footerSizeAt = 48
	footerCookie = "conectix"
)

// discard deletes the initrd after the test's VM has ended. It also makes the
// image's disk in the cache writable, so that Windows can delete it.
func discard(t *testing.T, initrd, disk string) {
	t.Helper()

	err := errors.Join(guestconn.DiscardInitrd(initrd), os.Chmod(disk, 0o600))
	if err != nil {
		t.Error(err)
	}
}

// imageDisk makes the workload image's disk in dir, and returns the image and a
// copy of the disk that the VM may have.
func imageDisk(t *testing.T, inputs, dir string) (imagedisk.Image, string) {
	t.Helper()

	cache, err := imagedisk.Open(filepath.Join(dir, "images"))
	if err != nil {
		t.Fatal(err)
	}

	image, err := cache.Image(t.Context(), filepath.Join(inputs, "oci"), "amd64", "")
	if err != nil {
		t.Fatal(err)
	}

	disk := filepath.Join(dir, "image.vhd")

	err = cow.Clone(t.Context(), image.Disk, disk)
	if err != nil {
		t.Fatal(err)
	}

	return image, disk
}

// sparseDisk clones an empty file so that Windows marks the copy sparse before
// enlarging it.
func sparseDisk(t *testing.T, dir, name string) string {
	t.Helper()

	empty := filepath.Join(dir, name+".empty")
	disk := filepath.Join(dir, name+".vhd")

	err := os.WriteFile(empty, nil, 0o600) //nolint:gosec // The test's own folder.
	if err == nil {
		err = cow.Clone(t.Context(), empty, disk)
	}

	if err == nil {
		err = os.Truncate(disk, scratchSize)
	}

	if err != nil {
		t.Fatal(err)
	}

	_ = os.Remove(empty)

	return disk
}

// rawSize returns the byte size of the disk at path without its VHD footer.
func rawSize(t *testing.T, path string) int64 {
	t.Helper()

	file, err := os.Open(path) //nolint:gosec // The test's own file.
	if err != nil {
		panic(fmt.Sprint("open a disk: ", err))
	}
	defer func() { _ = file.Close() }()

	info, err := file.Stat()
	if err != nil || info == nil {
		// A panic, because nilaway doesn't know that t.Fatal ends the test.
		panic(fmt.Sprint("measure a disk: ", err))
	}

	size := info.Size()
	if size >= sectorSize {
		last := make([]byte, sectorSize)

		_, err = file.ReadAt(last, size-sectorSize)
		if err != nil {
			panic(fmt.Sprint("read a disk's end: ", err))
		}

		//nolint:gosec // size >= sectorSize, so positive.
		if string(last[:len(footerCookie)]) == footerCookie &&
			binary.BigEndian.Uint64(last[footerSizeAt:])+sectorSize == uint64(size) {
			return size - sectorSize
		}
	}

	return size
}

// addFooters turns the raw disks into those that the driver takes, and returns the
// kernel's arguments, with the size of each disk.
func addFooters(t *testing.T, disks []workload.Disk) string {
	t.Helper()

	var args strings.Builder

	args.WriteString("panic=1")

	for _, disk := range disks {
		fmt.Fprintf(&args, " afakt.%s=%d", disk.Name, rawSize(t, disk.Path))

		err := hcs.AddFooter(disk.Path)
		if err != nil {
			t.Fatal(err)
		}
	}

	return args.String()
}

// machine copies the published files into a new folder, makes the disks, and puts
// the certificates of this boot into the initrd.
func machine(t *testing.T) (workload.Machine, supervisor.Config) {
	t.Helper()

	return machineWith(t, "", false)
}

// machineWith builds a VM spec. When work is set, it attaches that disk first,
// makes a sparse scratch disk with afakt.scratch.blank=1, and appends
// supervisor.FirstBoot when firstBoot is true.
func machineWith(t *testing.T, work string, firstBoot bool) (workload.Machine, supervisor.Config) {
	t.Helper()

	inputs := os.Getenv("AFAKT_VM_BASE")
	if inputs == "" {
		t.Fatal("set AFAKT_VM_BASE")
	}

	dir := t.TempDir()
	files := map[string]string{"kernel": "kernel", "base": "base.vhd"}

	if work == "" {
		files["workspace.ext4"] = "work.vhd"
	}

	for source, name := range files {
		err := cow.Clone(t.Context(), filepath.Join(inputs, source), filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
	}

	image, disk := imageDisk(t, inputs, dir)
	scratch, initrd := filepath.Join(dir, "scratch.vhd"), filepath.Join(dir, "initrd")

	host, credentials, err := guestconn.New()
	if work == "" {
		err = errors.Join(err, os.WriteFile(scratch, nil, 0o600), os.Truncate(scratch, scratchSize))
	} else {
		scratch = sparseDisk(t, dir, "scratch")
	}

	err = errors.Join(err, credentials.WriteInitrd(filepath.Join(inputs, "initrd"), initrd))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { discard(t, initrd, image.Disk) })

	var disks []workload.Disk
	if work == "" {
		disks = []workload.Disk{
			{Name: "base", Path: filepath.Join(dir, "base.vhd"), ReadOnly: true},
			{Name: "scratch", Path: scratch, ReadOnly: false},
			{Name: "work", Path: filepath.Join(dir, "work.vhd"), ReadOnly: false},
			{Name: "image", Path: disk, ReadOnly: true},
		}
	} else {
		disks = []workload.Disk{
			{Name: "work", Path: work, ReadOnly: false},
			{Name: "base", Path: filepath.Join(dir, "base.vhd"), ReadOnly: true},
			{Name: "scratch", Path: scratch, ReadOnly: false},
			{Name: "image", Path: disk, ReadOnly: true},
		}
	}

	commandLine := addFooters(t, disks)
	if work != "" {
		commandLine += " afakt.scratch.blank=1"
	}

	if firstBoot {
		commandLine += supervisor.FirstBoot
	}

	//nolint:exhaustruct_v5 // The rest is for a main process and for tunnels.
	config := supervisor.Config{
		Host: host, Create: image.Container(nil), Exited: func(int) {},
		SignedIn: func() {
			// Windows has the file open, so this fails at emptying it. The cleanup
			// tries again after the VM's end.
			t.Logf("discard the initrd at the sign-in: %v", guestconn.DiscardInitrd(initrd))
		},
	}

	return workload.Machine{
		Kernel: filepath.Join(dir, "kernel"), Initrd: initrd,
		CommandLine: commandLine, VCPUs: 2, MemoryBytes: memory,
		GuestPort: guestPort, Disks: disks,
	}, config
}

// start boots spec. After the test it destroys the VM, and logs the console of a
// failed test.
//
//nolint:ireturn // The VMDriver port returns the VM port.
func start(t *testing.T, spec workload.Machine) (port.VM, func() string) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "console")

	console, err := os.Create(path) //nolint:gosec // The test's own folder.
	if err != nil {
		t.Fatal(err)
	}

	read := func() string {
		data, _ := os.ReadFile(path) //nolint:gosec // The test's own file.

		return string(data)
	}

	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("console:\n%s", read())
		}

		_ = console.Close()
	})

	driver := hcs.Driver{Console: console}
	began := time.Now()

	running, err := driver.Start(t.Context(), spec)
	if err != nil || running == nil {
		panic(fmt.Sprint("start: ", err))
	}

	t.Logf("start: %v", time.Since(began))
	// It reports what giving back the VM's files failed at.
	t.Cleanup(func() { destroy(t, running) })

	return running, read
}

// bootSpec starts spec, signs its guest in, and checks that the console shows
// the kernel's first line.
//
//nolint:ireturn // The VMDriver port returns the VM port.
func bootSpec(
	t *testing.T, spec workload.Machine, config supervisor.Config,
) (port.VM, *supervisor.Guest) {
	t.Helper()

	began := time.Now()
	running, console := start(t, spec)

	guest, err := supervisor.Start(t.Context(), running.Guest(), config)
	if err != nil || guest == nil {
		panic(fmt.Sprint("sign the guest in: ", err))
	}

	t.Cleanup(guest.Close)
	t.Logf("start to the guest's container: %v", time.Since(began))

	if !strings.Contains(console(), "Linux version") {
		t.Errorf("the console lacks the kernel's first line: %q", console())
	}

	return running, guest
}

// boot starts a VM, signs its guest in, and has it make the container.
//
//nolint:ireturn // The VMDriver port returns the VM port.
func boot(t *testing.T) (port.VM, *supervisor.Guest) {
	t.Helper()

	spec, config := machine(t)

	return bootSpec(t, spec, config)
}

// run has the guest run a shell script, as a client of the control socket does. It
// returns the output, the error output and the exit code.
func run(t *testing.T, guest *supervisor.Guest, script, input string) string {
	t.Helper()

	router, err := control.NewRouter(guest, slog.Default())
	if err != nil || router == nil {
		panic(fmt.Sprint("router: ", err))
	}

	near, far := net.Pipe()
	go router.Serve(t.Context(), far)

	//nolint:exhaustruct_v5 // The required ones.
	err = control.Call(t.Context(), near, "exec", guestv1.ExecParams{
		Id: "script", Tunnel: control.TunnelIDs(),
		Command: guestv1.Command{Args: []string{"sh", "-c", script}, Dir: new("/workspace")},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}

	stream := control.NewStream(near)

	defer func() { _ = stream.Close() }()

	var out, errs strings.Builder

	_, writeErr := stream.Write([]byte(input))
	closeErr := stream.CloseWrite()

	code, err := stream.Copy(&out, &errs)

	err = errors.Join(writeErr, closeErr, err)
	if err != nil {
		t.Fatal(err)
	}

	return fmt.Sprintf("%q %q %d", out.String(), errs.String(), code)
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
			t.Errorf("exit = %+v, want %+v", exit, want)
		}
	case <-time.After(bootLimit):
		t.Fatal("the VM didn't end")
	}

	_, err := running.Guest().Accept()
	if !errors.Is(err, net.ErrClosed) {
		t.Errorf("accept after the VM's end: %v", err)
	}
}

//nolint:paralleltest // It logs times, so it runs alone.
func TestBootAndShutdown(t *testing.T) {
	running, guest := boot(t)

	got := run(t, guest, "cat; pwd; id -u; echo err >&2; exit 7", "abc\n")
	if want := `"abc\n/workspace\n1000\n" "err\n" 7`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}

	began := time.Now()

	err := guest.Save(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	ends(t, running, workload.VMExit{Status: 0, Reason: workload.VMStopped})
	t.Logf("save to the VM's end: %v", time.Since(began))
}

// The guest has the certificates of another boot.
//
//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestWrongCertificate(t *testing.T) {
	spec, _ := machine(t)
	_, other := machine(t)
	running, _ := start(t, spec)
	began := time.Now()

	_, err := supervisor.Start(t.Context(), running.Guest(), other)
	if err == nil || !strings.Contains(err.Error(), "refused each other's certificates") {
		t.Errorf("got %v", err)
	}

	t.Logf("start to the refusal: %v", time.Since(began))
}

//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestDestroy(t *testing.T) {
	running, _ := boot(t)
	began := time.Now()

	destroy(t, running)
	t.Logf("destroy: %v", time.Since(began))
	ends(t, running, workload.VMExit{Status: 0, Reason: workload.VMDestroyed})
}

// A guest that expects another size of a disk stops its init, so the kernel
// panics, and resets the VM a second later.
//
//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestFailedVM(t *testing.T) {
	spec, _ := machine(t)
	spec.CommandLine += " afakt.work=1"

	running, console := start(t, spec)
	began := time.Now()

	// The status is the service's HRESULT for an unexpected exit.
	ends(t, running, workload.VMExit{Status: -1070137082, Reason: workload.VMFailed})
	t.Logf("start to the failed VM's end: %v", time.Since(began))

	if !strings.Contains(console(), "Kernel panic") {
		t.Errorf("the console lacks the panic: %q", console())
	}
}

// TestFirstBoot formats a blank sparse workspace attached first, writes a file,
// saves, then boots the same workspace again without FirstBoot and reads it.
//
//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestFirstBoot(t *testing.T) {
	work := sparseDisk(t, t.TempDir(), "work")
	wantWork := fmt.Sprintf(" afakt.work=%d ", scratchSize)

	ok := t.Run("first", func(t *testing.T) {
		spec, config := machineWith(t, work, true)
		if !strings.Contains(spec.CommandLine, wantWork) {
			t.Fatalf("command line %q lacks %q", spec.CommandLine, wantWork)
		}

		running, guest := bootSpec(t, spec, config)
		if got := run(t, guest, "echo saved >/workspace/file", ""); got != `"" "" 0` {
			t.Fatalf("write: got %s", got)
		}

		err := guest.Save(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		ends(t, running, workload.VMExit{Status: 0, Reason: workload.VMStopped})
	})
	if !ok {
		t.FailNow()
	}

	t.Run("second", func(t *testing.T) {
		spec, config := machineWith(t, work, false)
		if !strings.Contains(spec.CommandLine, wantWork) {
			t.Fatalf("command line %q lacks %q", spec.CommandLine, wantWork)
		}

		running, guest := bootSpec(t, spec, config)
		if got := run(t, guest, "cat /workspace/file", ""); got != `"saved\n" "" 0` {
			t.Fatalf("read: got %s", got)
		}

		err := guest.Save(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		ends(t, running, workload.VMExit{Status: 0, Reason: workload.VMStopped})
	})
}
