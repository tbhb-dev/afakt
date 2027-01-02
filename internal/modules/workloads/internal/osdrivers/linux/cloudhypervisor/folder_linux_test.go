// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cloudhypervisor //nolint:testpackage // The folder and the options are unexported.

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

const (
	workImg = "work.img"
	homeImg = "home.img"
)

func testMachine(t *testing.T, dir string) workloads.Machine {
	t.Helper()

	for _, name := range []string{"vmlinuz", "initrd.img", "base.img", workImg, homeImg} {
		err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}

	return workloads.Machine{
		Kernel: filepath.Join(dir, "vmlinuz"), Initrd: filepath.Join(dir, "initrd.img"),
		CommandLine: "panic=1", VCPUs: 2, MemoryBytes: 512 << 20, GuestPort: 1024,
		Disks: []workloads.Disk{
			{Name: "base", Path: filepath.Join(dir, "base.img"), ReadOnly: true},
			{Name: "work", Path: filepath.Join(dir, workImg), ReadOnly: false},
			{Name: "home", Path: filepath.Join(dir, homeImg), ReadOnly: false},
		},
	}
}

func TestFolder(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	files, err := newFolder(dir, testMachine(t, dir))
	if err != nil {
		t.Fatal(err)
	}

	for link, source := range map[string]string{
		"ro/kernel": "vmlinuz", "ro/initrd": "initrd.img",
		"ro/base": "base.img", "disks/work": workImg, "disks/home": homeImg,
	} {
		linked, linkErr := os.Stat(filepath.Join(dir, link))
		original, sourceErr := os.Stat(filepath.Join(dir, source))

		if linkErr != nil || sourceErr != nil || !os.SameFile(linked, original) {
			t.Errorf("%s isn't a hard link to %s: %v, %v", link, source, linkErr, sourceErr)
		}
	}

	// A folder in use is refused and left alone.
	_, err = newFolder(dir, testMachine(t, t.TempDir()))
	if !errors.Is(err, fs.ErrExist) {
		t.Errorf("second folder: %v; want %v", err, fs.ErrExist)
	}

	_, err = os.Lstat(filepath.Join(files.disks, "work"))
	if err != nil {
		t.Error(err)
	}

	err = files.remove()
	if err != nil {
		t.Fatal(err)
	}

	checkEmpty(t, dir)
}

// checkEmpty checks that no directory is left and that a source disk still is.
func checkEmpty(t *testing.T, dir string) {
	t.Helper()

	for _, name := range []string{"ro", "disks", "run"} {
		_, err := os.Lstat(filepath.Join(dir, name))
		if !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s is left: %v", name, err)
		}
	}

	for _, name := range []string{workImg, homeImg} {
		_, err := os.Lstat(filepath.Join(dir, name))
		if err != nil {
			t.Error(err)
		}
	}
}

func TestBadMachine(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(*workloads.Machine){
		"no CPUs":     func(m *workloads.Machine) { m.VCPUs = 0 },
		"odd memory":  func(m *workloads.Machine) { m.MemoryBytes++ },
		"no port":     func(m *workloads.Machine) { m.GuestPort = 0 },
		"disk path":   func(m *workloads.Machine) { m.Disks[0].Name = "../x" },
		"taken name":  func(m *workloads.Machine) { m.Disks[0].Name = kernelName },
		"no file":     func(m *workloads.Machine) { m.Kernel += ".missing" },
		"a directory": func(m *workloads.Machine) { m.Initrd = filepath.Dir(m.Initrd) },
	} {
		dir := t.TempDir()
		machine := testMachine(t, dir)
		change(&machine)

		_, err := newFolder(dir, machine)
		if err == nil {
			t.Errorf("%s: no error", name)
		}

		checkEmpty(t, dir)
	}
}

func TestHypervisorArgs(t *testing.T) {
	t.Parallel()

	got := strings.Join(hypervisorArgs(testMachine(t, t.TempDir())), " ")
	want := "--api-socket path=/sockets/api.sock --kernel /images/kernel " +
		"--initramfs /images/initrd --cmdline console=ttyS0 panic=1 --cpus boot=2 " +
		"--memory size=512M,thp=off --vsock cid=3,socket=/sockets/v.sock " +
		"--disk path=/images/base,readonly=on,image_type=raw,serial=afakt-base " +
		"path=/disks/work,image_type=raw,serial=afakt-work " +
		"path=/disks/home,image_type=raw,serial=afakt-home " +
		"--serial tty --console off --guest-reset-action exit-vmm --landlock --landlock-rules " +
		"path=/images,access=r path=/disks,access=rw path=/sockets,access=rw"

	if got != want {
		t.Errorf("arguments = %s\nwant %s", got, want)
	}
}
