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
	"sync"
	"sync/atomic"
	"time"

	"github.com/mdlayher/vsock"
	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/guest/launch"
	"go.tbhb.dev/afakt/internal/guest/rpc"
	"go.tbhb.dev/afakt/internal/guest/runtime"
	"go.tbhb.dev/afakt/internal/guest/workspace"
)

const (
	hostCID        = 2
	controlPort    = 29173
	retryDelay     = 100 * time.Millisecond
	reconnectLimit = 30 * time.Second
	chunk          = 32768
	scanSize       = 1 << 20
	maxArchive     = 64 << 20
	cgroups        = "/sys/fs/cgroup"
	workDisk       = "/work"
	runUser        = 1000 // Runs the containers' commands.
	sealLimit      = 2 * time.Second
	// termGrace is what a process has to end after TERM. It's part of the
	// rpc.SaveLimit that a save has in all.
	termGrace = 500 * time.Millisecond
)

var _ error = unix.Errno(0)

var (
	errModuleLock = errors.New("kernel did not deny late module insertion with EPERM")
	errScratch    = errors.New("scratch is not blank")
)

type guest struct {
	setup   sync.Mutex
	docker  bool
	session atomic.Pointer[rpc.Session]
	// landlock says why the kernel can't limit a task. Then none starts.
	landlock error
}

func (supervisor *guest) forward(listener net.Listener, operation string) {
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}

		go supervisor.bridge(conn, operation)
	}
}

func (supervisor *guest) bridge(conn net.Conn, kind string) {
	defer func() { _ = conn.Close() }()

	if kind == "Git" {
		var buf [1]byte

		_, err := io.ReadFull(conn, buf[:])
		if err != nil {
			return
		}

		kind = "Fetch"
		if buf[0] == 'P' {
			kind = "Push"
		}
	}

	session := supervisor.session.Load()
	if session == nil {
		return
	}

	var empty rpc.Request

	h, err := session.Call(kind, empty, time.Hour)
	if err != nil {
		return
	}

	rpc.Bridge(h, conn)
}

//nolint:cyclop // One case per v1 operation.
func (supervisor *guest) handle(conn net.Conn, operation string, req rpc.Request) error {
	switch operation {
	case "Health":
		return nil
	case "SyncClock":
		err := unix.Settimeofday(&unix.Timeval{Sec: req.Unix, Usec: 0})
		if err != nil {
			return fmt.Errorf("sync clock: %w", err)
		}

		return nil
	case "PrepareWorkspace":
		return operationError(operation, workspace.Prepare(req.Ref))
	case "EnsureImage":
		return operationError(operation, errors.Join(runtime.Ready(), mountImage()))
	case "RunContainer":
		err := supervisor.configure(req)
		if err != nil {
			return err
		}

		return operationError(operation, runtime.Run(conn, req))
	case "Exec":
		return operationError(operation, runtime.Exec(conn, req))
	case "Signal":
		return operationError(operation, runtime.Signal(req))
	case "DialPort":
		return operationError(operation, rpc.Dial(conn, req.Port))
	case "WatchPorts":
		return operationError(operation, rpc.Watch(conn))
	case "ExtractChanges":
		return extract(conn, req)
	case "Shutdown":
		err := seal()
		if err != nil {
			return operationError(operation, err)
		}

		rpc.Answer(conn) // Powering off first can lose the confirmation.
		poweroff()

		return nil
	default:
		return workload.ErrUnsupported
	}
}

// seal stops the containers, syncs the disks and makes the work disk read-only.
// Nothing can write to it after that, so the host can be told that it's saved.
// Powering off under a running writer can leave zeros at the end of its file.
func seal() error {
	go unix.Sync() // Gets ahead while the containers end.

	runtime.StopContainers(cgroups, termGrace)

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

func (supervisor *guest) configure(req rpc.Request) error {
	supervisor.setup.Lock()
	defer supervisor.setup.Unlock()

	if supervisor.landlock != nil {
		return supervisor.landlock
	}

	if req.Docker && !supervisor.docker {
		err := daemon(
			"dockerd",
			"--containerd=/run/containerd/containerd.sock",
		)
		if err != nil {
			return fmt.Errorf("guest setup: %w", err)
		}

		supervisor.docker = true
	}

	return nil
}

func extract(conn net.Conn, req rpc.Request) error {
	if req.Limit <= 0 || req.Limit > maxArchive {
		return workload.ErrArchiveTooLarge
	}

	buf, err := workspace.Extract(req.Ref, req.Limit)
	if errors.Is(err, workload.ErrArchiveTooLarge) {
		return workload.ErrArchiveTooLarge
	}

	if err != nil {
		return fmt.Errorf("extract changes: %w", err)
	}

	for len(buf) > 0 {
		count := min(len(buf), chunk)

		err = rpc.Send(conn, rpc.Frame{Kind: "archive", Data: buf[:count], Offset: 0})
		if err != nil {
			return fmt.Errorf("send archive: %w", err)
		}

		buf = buf[count:]
	}

	return nil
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

func boot() error {
	for _, p := range []string{"/dev/pts", "/sys/fs/cgroup", "/work/workspace", "/work/result"} {
		const dirMode = 0o750

		err := os.MkdirAll(p, dirMode)
		if err != nil {
			return fmt.Errorf("guest setup: %w", err)
		}
	}

	// The run user can write to a new disk's workspace. What's in it stays as it is.
	err := os.Chown("/work/workspace", runUser, runUser)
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

	supervisor := new(guest)
	_, supervisor.landlock = launch.CheckLandlock()

	git, err := new(net.ListenConfig).Listen(context.Background(), "unix", "/run/git.sock")
	if err != nil {
		return fmt.Errorf("guest setup: %w", err)
	}

	go supervisor.forward(git, "Git")

	return supervisor.connect()
}

func (supervisor *guest) connect() error {
	var err error

	for {
		watchdog := time.AfterFunc(reconnectLimit, poweroff)

		var conn net.Conn
		for {
			conn, err = vsock.Dial(hostCID, controlPort, nil)
			if err == nil {
				break
			}

			time.Sleep(retryDelay)
		}

		session, err := rpc.New(conn, true)
		if err != nil {
			return fmt.Errorf("guest setup: %w", err)
		}

		supervisor.session.Store(&session)
		watchdog.Stop()

		_ = session.Serve(supervisor.handle)
		_ = session.Close()
	}
}

// Main runs the initramfs check, PID 1 or a transport helper.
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
		err = workspace.SSH()
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, err)

		if os.Getpid() == 1 {
			poweroff()

			return
		}

		os.Exit(1)
	}
}

func checkModuleLock() error {
	// Linux checks modules_disabled before checking for duplicate modules.
	// An unlocked kernel would return EEXIST for the loaded FUSE driver.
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

func operationError(name string, err error) error {
	if err != nil {
		return fmt.Errorf("%session: %w", name, err)
	}

	return nil
}
