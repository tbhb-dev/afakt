// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package pid1

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/mdlayher/vsock"
	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/guest/agent"
	"go.tbhb.dev/afakt/internal/guest/launch"
	"go.tbhb.dev/afakt/internal/guest/runtime"
	"go.tbhb.dev/afakt/internal/support/guestconn"
)

const (
	hostCID        = 2
	controlPort    = 29173
	retryDelay     = 100 * time.Millisecond
	scanSize       = 1 << 20
	cgroups        = "/sys/fs/cgroup"
	workDisk       = "/work"
	bootFileFolder = "/run/afakt" // In memory. /init puts the boot files there.
	tasks          = "/run/tasks" // On the scratch disk, for the processes' output.
	private        = 0o700
	runUser        = 1000 // Runs the containers' commands.
	sealLimit      = 2 * time.Second
)

var _ error = unix.Errno(0)

var (
	errModuleLock = errors.New("kernel did not deny late module insertion with EPERM")
	errScratch    = errors.New("scratch is not blank")
	errCommand    = errors.New("unknown command")
)

// seal stops the containers, syncs the disks and makes the work disk read-only.
// Nothing can write to it after that, so the host can be told that it's saved.
// Powering off under a running writer can leave zeros at the end of its file.
func seal(grace time.Duration) error {
	go unix.Sync() // Gets ahead while the containers end.

	err := runtime.StopContainers(cgroups, grace)
	if err != nil {
		return err //nolint:wrapcheck // It says what still runs.
	}

	for deadline := time.Now().Add(sealLimit); ; time.Sleep(retryDelay) {
		unix.Sync()

		err := unix.Mount("", workDisk, "", unix.MS_REMOUNT|unix.MS_RDONLY, "")
		if err == nil {
			return nil
		}

		if !errors.Is(err, unix.EBUSY) || time.Now().After(deadline) {
			return fmt.Errorf("make %s read-only: %w", workDisk, err)
		}

		// Something outside the containers still writes. This spares PID 1.
		_ = unix.Kill(-1, unix.SIGKILL)
	}
}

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

func makeBootFolders() error {
	for _, p := range []string{"/dev/pts", "/sys/fs/cgroup", "/work/workspace"} {
		err := os.MkdirAll(p, private)
		if err != nil {
			return fmt.Errorf("guest setup: %w", err)
		}
	}

	const resultMode = 0o750

	err := os.MkdirAll("/work/result", resultMode) // #nosec G301 -- Group 0 users read /result.
	if err != nil {
		return fmt.Errorf("guest setup: %w", err)
	}

	return nil
}

func boot() error {
	// Only a host that signs the guest in adds them to the initramfs.
	_, err := os.Stat(filepath.Join(bootFileFolder, guestconn.BootFolder))
	if err != nil {
		return fmt.Errorf("no boot files from the host: %w", err)
	}

	err = makeBootFolders()
	if err != nil {
		return err
	}

	// The run user can write to a new disk's workspace. What's in it stays as it is.
	err = os.Chown("/work/workspace", runUser, runUser)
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

	err = os.Mkdir(tasks, private)
	if err != nil {
		return fmt.Errorf("guest setup: %w", err)
	}

	return serve()
}

// serve signs in to the host, and returns once that session is over.
func serve() error {
	//nolint:exhaustruct_v5 // Run and Prepare set the rest.
	container := &runtime.Workload{Root: runtime.Root, Logs: tasks}
	container.Prepare = func(disk string) error {
		_, err := launch.CheckLandlock()
		if err != nil {
			return err //nolint:wrapcheck // It says that the kernel can't limit a task.
		}

		err = errors.Join(runtime.Ready(), mountImage(disk))
		if err == nil {
			container.Daemon, err = runtime.Connect()
		}

		return err //nolint:wrapcheck // Each names its step.
	}

	//nolint:wrapcheck // It says what ended the session.
	return agent.Run(context.Background(), agent.Config{
		Folder: bootFileFolder, Workload: container, Save: seal,
		Dial: func(ctx context.Context) (net.Conn, error) {
			return vsock.DialContext(ctx, hostCID, controlPort, nil)
		},
		SetClock: func(now time.Time) error {
			return unix.Settimeofday(new(unix.NsecToTimeval(now.UnixNano())))
		},
		Network: nil, // The guest's own network.
	})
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
