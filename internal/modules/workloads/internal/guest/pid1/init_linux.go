// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package pid1

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

const (
	guestProgram = "/sbin/afakt-guest"
	retryDelay   = 100 * time.Millisecond
	scanSize     = 1 << 20
	private      = 0o700
	runUser      = 1000 // Runs the containers' commands.
)

var _ error = unix.Errno(0)

var (
	errModuleLock = errors.New("kernel did not deny late module insertion with EPERM")
	errScratch    = errors.New("scratch is not blank")
	errCommand    = errors.New("unknown command")
)

func poweroff() { _ = unix.Reboot(unix.LINUX_REBOOT_CMD_POWER_OFF) }

func daemon(name string, args ...string) error {
	//nolint:gosec // Only PID 1 selects the daemon.
	cmd := exec.CommandContext(
		context.Background(),
		name,
		args...,
	)

	err := cmd.Start()
	if err != nil {
		return fmt.Errorf("guest setup: %w", err)
	}

	go func() { _ = cmd.Wait() }()

	return nil
}

// The guest's listeners need loopback. It has no other network interface.
func loopbackUp() error {
	data, err := exec.CommandContext(context.Background(), "ip", "link", "set", "lo", "up").
		CombinedOutput()
	if err != nil {
		return fmt.Errorf("ip link set lo up: %s: %w", data, err)
	}

	return nil
}

func boot() error {
	// Only a host that signs the guest in adds them to the initramfs.
	_, err := os.Stat(workloads.GuestBootFolder)
	if err != nil {
		return fmt.Errorf("no boot files from the host: %w", err)
	}

	for _, p := range []string{"/dev/pts", "/sys/fs/cgroup", workloads.GuestWorkspacePath, "/work/result"} {
		const dirMode = 0o750

		err := os.MkdirAll(p, dirMode)
		if err != nil {
			return fmt.Errorf("guest setup: %w", err)
		}
	}

	// The run user can write to a new disk's workspace. What's in it stays as it is.
	err = os.Chown(workloads.GuestWorkspacePath, runUser, runUser)
	if err != nil {
		return fmt.Errorf("guest setup: %w", err)
	}

	err = unix.Mount("devpts", "/dev/pts", "devpts", 0, "mode=0620,ptmxmode=0666")
	if err != nil {
		return fmt.Errorf("guest setup: %w", err)
	}

	err = unix.Mount("cgroup2", "/sys/fs/cgroup", "cgroup2", 0, "")
	if err != nil {
		return fmt.Errorf("guest setup: %w", err)
	}

	err = loopbackUp()
	if err != nil {
		return fmt.Errorf("guest setup: %w", err)
	}

	err = daemon("containerd")
	if err != nil {
		return fmt.Errorf("guest setup: %w", err)
	}

	err = os.Mkdir(workloads.GuestTasksFolder, private)
	if err != nil {
		return fmt.Errorf("guest setup: %w", err)
	}

	return serve()
}

// serve runs afakt-guest until its connection to the host is over.
func serve() error {
	cmd := exec.CommandContext(context.Background(), guestProgram)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr

	err := cmd.Run()
	if err != nil {
		return fmt.Errorf("%s: %w", guestProgram, err)
	}

	return nil
}

// Main runs PID 1, or one of the checks and helpers of /init. PID 1 always powers
// off at the end, because the kernel panics when it returns. That doesn't wait
// for a save that hangs.
//
//nolint:cyclop // One case for each command.
func Main() {
	var err error

	switch {
	case len(os.Args) == 3 && os.Args[1] == "blank":
		err = blank(os.Args[2])
	case len(os.Args) == 3 && os.Args[1] == "disk":
		err = printDisk(os.Args[2])
	case len(os.Args) == 2 && os.Args[1] == "check-module-lock":
		err = checkModuleLock()
	case os.Getpid() == 1:
		err = boot()
	default:
		err = errCommand
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}

	if os.Getpid() == 1 {
		poweroff()
	}

	if err != nil {
		os.Exit(1)
	}
}

func checkModuleLock() error {
	// Linux checks modules_disabled before inspecting the file descriptor.
	// With /dev/null on stdin, privileged init gets EPERM only when locked.
	if !errors.Is(unix.FinitModule(unix.Stdin, "", 0), unix.EPERM) {
		return errModuleLock
	}

	return nil
}

func blank(path string) error {
	disk, err := os.Open(path) //nolint:gosec // Init checked the disk and size.
	if err != nil {
		return fmt.Errorf("guest setup: %w", err)
	}
	defer func() { _ = disk.Close() }()

	zero := make([]byte, scanSize)

	buf := make([]byte, len(zero))
	for {
		count, err := disk.Read(buf)
		if !bytes.Equal(buf[:count], zero[:count]) {
			return errScratch
		}

		if err == io.EOF {
			return nil
		}

		if err != nil {
			return fmt.Errorf("guest setup: %w", err)
		}
	}
}
