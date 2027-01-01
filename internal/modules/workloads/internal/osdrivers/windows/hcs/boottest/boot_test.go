// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build windows

// Package boottest_test boots the published guest for Hyper-V through the hcs
// driver. Run it by hand on Windows, as an account in Hyper-V Administrators.
// AFAKT_VM_BASE names a folder with what these commands put into it. Run them in
// the repository's root, on a system with oras and mkfs.ext4:
//
//	vm=$(mktemp -d)
//	oras pull -o "$vm" "$(grep -v '^#' \
//	  internal/modules/workloads/internal/adapters/vmimage/hyperv/images.txt)"
//	tar -xf "$vm/next-hyperv-amd64.tar" -C "$vm"
//	oras copy --platform linux/amd64 --to-oci-layout \
//	  ghcr.io/tbhb-dev/afakt-base-alpine:latest "$vm/oci:latest"
//	truncate -s 256M "$vm/workspace.ext4" && mkfs.ext4 -qF "$vm/workspace.ext4"
//
// Build the test with this command, which prints the program's path, and copy it
// to Windows:
//
//	bazelisk build --platforms=@rules_go//go/toolchain:windows_amd64 \
//	  //internal/modules/workloads/internal/osdrivers/windows/hcs/boottest:boottest_test
//
// Then run it with -test.v. TEMP needs 10 GB. The test fails without its folder,
// and never skips.
package boottest_test

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/bootfiles"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/cow"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/guesttest"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/imagedisk"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/vmfiles"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/windows/hcs"
)

const (
	bootLimit = time.Minute

	memory    = 2 << 30
	blankSize = 2 << 30 // Of the scratch disk, and of a workspace to format.
	guestPort = 29174   // The port that the published guest dials.
)

// instance is one boot's VM, with what its host needs to sign the guest in.
type instance struct {
	spec        workloads.Machine
	certificate tls.Certificate
	image       imagedisk.Image
}

// blankDisk makes an empty disk. It isn't sparse, because Windows attaches no
// sparse disk.
func blankDisk(t *testing.T, dir, name string) string {
	t.Helper()

	disk := filepath.Join(dir, name+".vhd")

	err := os.WriteFile(disk, nil, 0o600)
	if err == nil {
		err = os.Truncate(disk, blankSize)
	}

	if err != nil {
		t.Fatal(err)
	}

	return disk
}

// commandLine has the size of each disk, without the footer that the driver needs.
func commandLine(t *testing.T, disks []workloads.Disk) string {
	t.Helper()

	var args strings.Builder

	args.WriteString("panic=1 afakt.packs=none")

	for _, disk := range disks {
		info, err := os.Stat(disk.Path)
		if err != nil || info == nil {
			// A panic, because nilaway doesn't know that t.Fatal ends the test.
			panic(fmt.Sprint("measure a disk: ", err))
		}

		fmt.Fprintf(&args, " afakt.%s=%d", disk.Name, info.Size())
	}

	return args.String()
}

// machine makes the disks of a VM, and the certificates of this boot in its
// initrd, and gives the VM files of its own in a new folder.
func machine(t *testing.T) instance {
	t.Helper()

	return machineWith(t, "", false)
}

// machineWith builds a VM spec. When work is set, it attaches that disk first,
// makes the scratch disk with afakt.scratch.blank=1, and appends
// vmprovider.FirstBoot when firstBoot is true.
func machineWith(t *testing.T, work string, firstBoot bool) instance {
	t.Helper()

	inputs := os.Getenv("AFAKT_VM_BASE")
	if inputs == "" {
		t.Fatal("set AFAKT_VM_BASE")
	}

	dir := t.TempDir()

	cache, err := imagedisk.Open(filepath.Join(dir, "images"))
	if err != nil {
		t.Fatal(err)
	}

	image, err := cache.Image(t.Context(), filepath.Join(inputs, "oci"), "amd64", "")
	if err != nil {
		t.Fatal(err)
	}

	identity, files, err := bootfiles.New("wl_boottest")
	initrd := filepath.Join(dir, "initrd")

	err = errors.Join(err, files.WriteInitrd(filepath.Join(inputs, "initrd"), initrd))
	if err != nil {
		t.Fatal(err)
	}

	disks := machineDisks(t, inputs, dir, work, image.Disk)

	args := commandLine(t, disks)
	if work != "" {
		args += " afakt.scratch.blank=1"
	}

	if firstBoot {
		args += vmprovider.FirstBoot
	}

	spec, err := vmfiles.Host().Give(workloads.Machine{
		Kernel: filepath.Join(inputs, "kernel"), Initrd: initrd,
		CommandLine: args, VCPUs: 2, MemoryBytes: memory,
		GuestPort: guestPort, Disks: disks,
	}, filepath.Join(dir, "vm"))
	if err != nil {
		t.Fatal(err)
	}

	return instance{spec: spec, certificate: identity.Certificate, image: image}
}

// machineDisks lists a VM's disks in the order that Windows attaches them. A
// workspace of the caller comes first, and a new one after the scratch disk.
func machineDisks(t *testing.T, inputs, dir, work, image string) []workloads.Disk {
	t.Helper()

	disks := []workloads.Disk{
		{Name: "base", Path: filepath.Join(inputs, "base"), ReadOnly: true},
		{Name: "scratch", Path: blankDisk(t, dir, "scratch"), ReadOnly: false},
	}

	workspace := workloads.Disk{Name: "work", Path: work, ReadOnly: false}
	if work == "" {
		workspace.Path = filepath.Join(dir, "work.vhd")

		err := cow.Clone(t.Context(), filepath.Join(inputs, "workspace.ext4"), workspace.Path)
		if err != nil {
			t.Fatal(err)
		}

		disks = append(disks, workspace)
	} else {
		// The last VM left it with its footer.
		err := vmfiles.Host().Cut(work)
		if err != nil {
			t.Fatal(err)
		}

		disks = slices.Insert(disks, 0, workspace)
	}

	return append(disks, workloads.Disk{Name: "image", Path: image, ReadOnly: true})
}

// start boots spec. After the test it destroys the VM, and logs the console of a
// failed test.
//
//nolint:ireturn // The test passes on the VM that HCS started.
func start(t *testing.T, spec workloads.Machine) (hypervisor.VM, func() string) {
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

// signIn accepts the guest's connection, and signs it in as the host with this
// certificate.
func signIn(
	t *testing.T, running hypervisor.VM, certificate tls.Certificate,
) (*guesttest.Session, error) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), bootLimit)
	defer cancel()
	// Closing the listener ends the wait for a guest that never dials.
	defer context.AfterFunc(ctx, func() { _ = running.Guest().Close() })()

	conn, err := running.Guest().Accept()
	if err != nil || conn == nil {
		panic(fmt.Sprint("accept the guest: ", err))
	}

	return guesttest.SignIn(ctx, conn, certificate)
}

// boot starts made, signs its guest in, starts the image's container, and checks
// that the console shows the kernel's first line.
//
//nolint:ireturn // It returns the VM of start with its guest.
func boot(t *testing.T, made instance) (hypervisor.VM, *guesttest.Session) {
	t.Helper()

	began := time.Now()
	running, console := start(t, made.spec)

	session, err := signIn(t, running, made.certificate)
	if err != nil || session == nil {
		panic(fmt.Sprint("sign the guest in: ", err))
	}

	t.Cleanup(func() { _ = session.Close() })
	guesttest.Hold(t, session, made.image.Container(nil))
	t.Logf("start to the guest's container: %v", time.Since(began))

	if !strings.Contains(console(), "Linux version") {
		t.Errorf("the console lacks the kernel's first line: %q", console())
	}

	return running, session
}

// run has the guest run a shell script in the workspace. It returns the output,
// the error output and the exit code.
func run(t *testing.T, session *guesttest.Session, script, input string) string {
	t.Helper()

	return guesttest.Run(t, session, guesttest.Command{
		ID: "script", Dir: "/workspace", Input: input, Args: []string{"sh", "-c", script},
	})
}

func destroy(t *testing.T, running hypervisor.VM) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), bootLimit)
	defer cancel()

	err := running.Destroy(ctx)
	if err != nil {
		t.Errorf("destroy: %v", err)
	}
}

// ends checks how the VM ended and that its guest port closed.
func ends(t *testing.T, running hypervisor.VM, want workloads.VMExit) {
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
	running, session := boot(t, machine(t))

	got := run(t, session, "cat; pwd; id -u; echo err >&2; exit 7", "abc\n")
	if want := `"abc\n/workspace\n1000\n" "err\n" 7`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}

	began := time.Now()

	guesttest.Save(t, session)
	ends(t, running, workloads.VMExit{Status: 0, Reason: workloads.VMStopped})
	t.Logf("save to the VM's end: %v", time.Since(began))
}

// The guest has the certificates of another boot.
//
//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestWrongCertificate(t *testing.T) {
	made, other := machine(t), machine(t)
	running, _ := start(t, made.spec)
	began := time.Now()

	_, err := signIn(t, running, other.certificate)
	if !errors.Is(err, guesttest.ErrHandshake) || !strings.Contains(err.Error(), "bad certificate") {
		t.Errorf("got %v", err)
	}

	t.Logf("start to the refusal: %v", time.Since(began))
}

//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestDestroy(t *testing.T) {
	running, _ := boot(t, machine(t))
	began := time.Now()

	destroy(t, running)
	t.Logf("destroy: %v", time.Since(began))
	ends(t, running, workloads.VMExit{Status: 0, Reason: workloads.VMDestroyed})
}

// A guest that expects another size of a disk stops its init, so the kernel
// panics, and resets the VM a second later.
//
//nolint:paralleltest // One VM at a time keeps the times comparable.
func TestFailedVM(t *testing.T) {
	spec := machine(t).spec
	spec.CommandLine += " afakt.work=1"

	running, console := start(t, spec)
	began := time.Now()

	// The status is the service's HRESULT for an unexpected exit.
	ends(t, running, workloads.VMExit{Status: -1070137082, Reason: workloads.VMFailed})
	t.Logf("start to the failed VM's end: %v", time.Since(began))

	if !strings.Contains(console(), "Kernel panic") {
		t.Errorf("the console lacks the panic: %q", console())
	}
}

// TestFirstBoot formats a blank sparse workspace attached first, writes a file,
// saves, then boots the same workspace again without FirstBoot and reads it.
func TestFirstBoot(t *testing.T) {
	t.Parallel()

	work := blankDisk(t, t.TempDir(), "work")

	bootWorkspace(t, work, true, "echo saved >/workspace/file", `"" "" 0`)
	bootWorkspace(t, work, false, "cat /workspace/file", `"saved\n" "" 0`)
}

func bootWorkspace(t *testing.T, work string, firstBoot bool, script, want string) {
	t.Helper()

	made := machineWith(t, work, firstBoot)
	wantWork := fmt.Sprintf(" afakt.work=%d ", blankSize)

	if !strings.Contains(made.spec.CommandLine, wantWork) {
		t.Fatalf("command line %q lacks %q", made.spec.CommandLine, wantWork)
	}

	running, session := boot(t, made)
	if got := run(t, session, script, ""); got != want {
		t.Fatalf("%q: got %s, want %s", script, got, want)
	}

	guesttest.Save(t, session)
	ends(t, running, workloads.VMExit{Status: 0, Reason: workloads.VMStopped})
	destroy(t, running)
}
