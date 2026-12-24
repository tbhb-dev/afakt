// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package erofstest_test boots our kernel, which mounts a disk that imagedisk wrote.
package erofstest_test

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/imagedisk/imagedisktest"
)

//nolint:gochecknoglobals // A test flag.
var kernel = flag.String("guest-kernel", "", "the kernel to boot")

// As the first process of the VM, this binary lists what the kernel mounts and powers off.
func TestMain(m *testing.M) {
	if os.Getpid() != 1 {
		os.Exit(m.Run())
	}

	err := errors.Join(os.MkdirAll("/dev", 0o700), syscall.Mount("dev", "/dev", "devtmpfs", 0, ""))
	fmt.Println("listed:", errors.Join(err, list("vda"), list("vdb")))

	_ = syscall.Reboot(syscall.LINUX_REBOOT_CMD_POWER_OFF)
}

func list(device string) error {
	root := "/" + device

	made := os.Mkdir(root, 0o700)

	err := errors.Join(made, syscall.Mount("/dev/"+device, root, "erofs", syscall.MS_RDONLY, ""))
	if err != nil {
		return fmt.Errorf("mount %s: %w", device, err)
	}

	//nolint:wrapcheck // The caller prints it.
	return filepath.WalkDir(root, func(name string, found fs.DirEntry, err error) error {
		var st syscall.Stat_t //nolint:varnamelen // It fills the line below.

		var data []byte

		var attr [64]byte

		err = errors.Join(err, syscall.Lstat(name, &st))
		if found.Type().IsRegular() {
			data, _ = os.ReadFile(filepath.Clean(name)) //nolint:gosec // The guest runs alone.
		}

		target, _ := os.Readlink(name)
		// The fixture's one attribute. A kernel without extended attributes finds none.
		size, _ := syscall.Getxattr(name, "user.note", attr[:])
		fmt.Println(device, strings.TrimPrefix(name, root), st.Mode, st.Uid, st.Gid, st.Nlink,
			st.Rdev, st.Mtim.Sec, target, string(attr[:max(size, 0)]), sha256.Sum256(data))

		return err
	})
}

// initramfs is a newc archive that holds only /init.
func initramfs(program []byte) []byte {
	var out bytes.Buffer

	add := func(name string, mode int, data []byte) {
		// ino, mode, uid, gid, nlink, mtime, size, four device numbers, name size, check.
		const header = "070701%08X%08X%032X%08X%032X%08X%08X%s\x00"
		fmt.Fprintf(&out, header, 1, mode, 0, len(data), 0, len(name)+1, 0, name)
		out.Write(make([]byte, -out.Len()&3))
		out.Write(data)
		out.Write(make([]byte, -out.Len()&3))
	}
	add("init", 0o100755, program)
	add("TRAILER!!!", 0, nil)

	return out.Bytes()
}

// TestKernelMounts needs /dev/kvm, and cloud-hypervisor and mkfs.erofs 1.7 or later on PATH:
//
//	bazelisk build //images/kernel:virtio-amd64
//	bazelisk run --test_env=PATH //images/kernel/erofstest:erofstest_test -- \
//	  -test.run=KernelMounts -test.v -guest-kernel="$PWD/bazel-bin/images/kernel/virtio-amd64/kernel"
//
//nolint:paralleltest // It is the only test that boots.
func TestKernelMounts(t *testing.T) {
	if *kernel == "" {
		t.Skip("no -guest-kernel")
	}

	layers, merged := imagedisktest.Fixture()
	disk, dir := imagedisktest.Write(t, layers...), t.TempDir()
	reference, console := filepath.Join(dir, "reference.erofs"), filepath.Join(dir, "console")

	program, err := os.ReadFile("/proc/self/exe")

	err = errors.Join(err, os.WriteFile(filepath.Join(dir, "initrd"), initramfs(program), 0o600),
		os.WriteFile(filepath.Join(dir, "flat.tar"), imagedisktest.Pack(t, merged), 0o600))
	if err != nil {
		t.Fatal(err)
	}

	run := func(program string, args ...string) {
		//nolint:gosec // Test paths.
		out, err := exec.CommandContext(t.Context(), program, args...).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", program, err, out)
		}
	}

	run("mkfs.erofs", "--tar=f", "-b4096", reference, filepath.Join(dir, "flat.tar"))

	raw := ",readonly=on,image_type=raw"
	run("cloud-hypervisor", "--kernel", *kernel, "--initramfs", filepath.Join(dir, "initrd"),
		"--memory", "size=512M", "--disk", "path="+disk+raw, "path="+reference+raw,
		"--serial", "file="+console, "--console", "off", "--guest-reset-action", "exit-vmm",
		"--cmdline", "console=ttyS0 loglevel=4 panic=-1")

	output, err := os.ReadFile(filepath.Clean(console))
	listed := map[string][]string{}

	for line := range strings.Lines(string(output)) {
		device, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
		listed[device] = append(listed[device], rest)
	}

	// Both disks show no attribute on a kernel that can't read them, so look for it.
	ours, kept := listed["vda"], bytes.Contains(output, []byte(" kept "))
	if !slices.Contains(listed["listed:"], "<nil>") || !kept || !slices.Equal(ours, listed["vdb"]) {
		t.Fatalf("the disks differ, or no attribute is readable: %v\n%s", err, output)
	}
}
