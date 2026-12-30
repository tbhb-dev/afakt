// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cloudhypervisor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	workloads "go.tbhb.dev/afakt/internal/modules/workloads"
)

const (
	kernelName = "kernel"
	initrdName = "initrd"
	apiName    = "api.sock"
	vsockName  = "v.sock"

	privateDir = 0o700
	mebibyte   = 1 << 20
)

var (
	errMachine = errors.New("invalid machine")

	// A virtio disk serial holds 20 bytes, and "afakt-" takes six.
	diskName = regexp.MustCompile("^[a-z0-9-]{1,14}$")
)

// folder holds the three directories that the sandbox binds.
type folder struct {
	root, images, disks, run string
}

func checkMachine(machine workloads.Machine) error {
	if machine.VCPUs < 1 || machine.MemoryBytes < mebibyte || machine.MemoryBytes%mebibyte != 0 ||
		machine.GuestPort == 0 {
		return fmt.Errorf("%w: needs CPUs, whole MiB of memory and a guest port", errMachine)
	}

	for _, disk := range machine.Disks {
		if !diskName.MatchString(disk.Name) {
			return fmt.Errorf("%w: disk name %q", errMachine, disk.Name)
		}
	}

	return nil
}

// newFolder creates the directories and links the machine's files into them.
// It fails if one of them exists, and leaves that one alone.
func newFolder(dir string, machine workloads.Machine) (folder, error) {
	err := checkMachine(machine)
	if err != nil {
		return folder{}, err
	}

	root, err := filepath.Abs(dir)
	if err != nil {
		return folder{}, fmt.Errorf("VM folder: %w", err)
	}

	files := folder{
		root:   root,
		images: filepath.Join(root, "ro"),
		disks:  filepath.Join(root, "disks"),
		run:    filepath.Join(root, "run"),
	}

	made := []string{files.images, files.disks, files.run}
	for i, path := range made {
		err = os.Mkdir(path, privateDir)
		if err != nil {
			return folder{}, errors.Join(fmt.Errorf("VM folder: %w", err), removeAll(made[:i]))
		}
	}

	err = files.link(machine)
	if err != nil {
		return folder{}, errors.Join(err, files.remove())
	}

	return files, nil
}

// link gives the sandbox each file by a hard link, so a disk's data stays in
// the caller's file.
func (f folder) link(machine workloads.Machine) error {
	links := map[string]string{
		filepath.Join(f.images, kernelName): machine.Kernel,
		filepath.Join(f.images, initrdName): machine.Initrd,
	}

	for _, disk := range machine.Disks {
		dir := f.disks
		if disk.ReadOnly {
			dir = f.images
		}

		path := filepath.Join(dir, disk.Name)
		if _, taken := links[path]; taken {
			return fmt.Errorf("%w: two files named %q", errMachine, disk.Name)
		}

		links[path] = disk.Path
	}

	for name, source := range links {
		info, err := os.Lstat(source)
		if err != nil {
			return fmt.Errorf("VM file: %w", err)
		}

		if !info.Mode().IsRegular() {
			return fmt.Errorf("%w: %q isn't a regular file", errMachine, source)
		}

		err = os.Link(source, name)
		if err != nil {
			return fmt.Errorf("link a VM file (it must share a file system with %q): %w",
				f.root, err)
		}
	}

	return nil
}

// remove deletes the links and sockets. The console file and the sources stay.
func (f folder) remove() error { return removeAll([]string{f.images, f.disks, f.run}) }

func removeAll(paths []string) error {
	failures := make([]error, 0, len(paths))

	for _, path := range paths {
		failures = append(failures, os.RemoveAll(path))
	}

	return errors.Join(failures...)
}

// hypervisorArgs are Cloud Hypervisor's options, with paths inside the sandbox.
// The machine must have passed checkMachine.
func hypervisorArgs(machine workloads.Machine) []string {
	args := []string{
		"--api-socket", "path=/sockets/" + apiName,
		"--kernel", "/images/" + kernelName,
		"--initramfs", "/images/" + initrdName,
		"--cmdline", strings.TrimSpace("console=ttyS0 " + machine.CommandLine),
		"--cpus", "boot=" + strconv.Itoa(machine.VCPUs),
		"--memory", fmt.Sprintf("size=%dM,thp=off", machine.MemoryBytes/mebibyte),
		"--vsock", "cid=3,socket=/sockets/" + vsockName,
	}

	if len(machine.Disks) > 0 {
		args = append(args, "--disk")
	}

	for _, disk := range machine.Disks {
		option := "path=/disks/" + disk.Name
		if disk.ReadOnly {
			option = "path=/images/" + disk.Name + ",readonly=on"
		}

		args = append(args, option+",image_type=raw,serial=afakt-"+disk.Name)
	}

	return append(args,
		"--serial", "tty", "--console", "off",
		// A reboot ends the VM, as a poweroff does.
		"--guest-reset-action", "exit-vmm",
		"--landlock", "--landlock-rules",
		"path=/images,access=r", "path=/disks,access=rw", "path=/sockets,access=rw",
	)
}
