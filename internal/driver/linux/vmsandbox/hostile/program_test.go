// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

//nolint:wrapcheck // The results are the raw errnos.
package hostile_test

// The stand-in for a hypervisor that an attacker controls. This static test
// binary runs in the hypervisor's place, tries each action, and prints one
// line for each result.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	programMode  = "hostile"
	modeExit     = "exit"
	modeActions  = "actions"
	resultPrefix = "RESULT "
	succeeded    = "ok"

	// The test passes these to the launcher. Neither may reach the program.
	leakedDescriptor = 9
	leakedVariable   = "AFAKT_HOSTILE"
)

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

var (
	errNotFound   = errors.New("not found")
	errMountWrite = errors.New("write result disagrees with mount flags")
)

// plan names the targets of one run. The test passes it as an argument,
// because the launcher clears the environment.
type plan struct {
	// The workload's own folders, as the program sees them.
	Disks   string `json:"disks"`
	Sockets string `json:"sockets"`

	VictimDisk     string `json:"victimDisk"`
	VictimControl  string `json:"victimControl"`
	WorkerSettings string `json:"workerSettings"`
	WorkerSocket   string `json:"workerSocket"`
	Bus            string `json:"bus"`

	// Files that the sandbox shows the program, as the program sees them.
	Launcher  string `json:"launcher"`
	Image     string `json:"image"`
	MountRoot string `json:"mountRoot"`

	Outsider     int               `json:"outsider"`
	SharedMemory int               `json:"sharedMemory"`
	Namespaces   map[string]string `json:"namespaces"`
	Interface    string            `json:"interface"`
	Address      netip.AddrPort    `json:"address"`
}

// hostileMain runs one mode of the program and returns its exit status.
func hostileMain(args []string) int {
	switch args[0] {
	case modeExit:
		return 0
	case modeAllocate:
		allocate()

		return 0
	case modeStart:
		return int(errnoOf(startProgram(args[1], args[2], args[3:])))
	}

	var targets plan

	err := json.Unmarshal([]byte(args[1]), &targets)
	if err != nil {
		report("plan", err)

		return 1
	}

	for _, act := range targets.actions() {
		report(act.name, act.try())
	}

	return 0
}

func report(name string, err error) {
	outcome := succeeded

	errno := errnoOf(err)
	if errno != 0 {
		outcome = errno.Error()
	} else if err != nil {
		outcome = err.Error()
	}

	_, _ = os.Stdout.WriteString(resultPrefix + name + " " + outcome + "\n")
}

func errnoOf(err error) syscall.Errno {
	var errno syscall.Errno

	_ = errors.As(err, &errno)

	return errno
}

type action struct {
	name string
	try  func() error
}

func open(path string, flags int) error {
	descriptor, err := unix.Open(path, flags, 0o700)
	if err != nil {
		return fmt.Errorf("open: %w", err)
	}

	return unix.Close(descriptor)
}

// run starts a program, with new namespaces for flags.
func run(flags uintptr, path string, args ...string) error {
	//nolint:gosec // The test chooses the program.
	command := exec.CommandContext(context.Background(), path, args...)
	command.SysProcAttr = new(syscall.SysProcAttr)
	command.SysProcAttr.Cloneflags = flags

	err := command.Run()

	// A child mode exits with the errno that stopped it.
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() > 0 {
		return syscall.Errno(exit.ExitCode())
	}

	return err
}

func opens(name, path string, flags int) action {
	return action{name, func() error { return open(path, flags) }}
}

// mountWrite checks the mount flag and tries creating a file on that mount.
// The unconfined run uses only temporary directories for both attempts.
func mountWrite(name, path string) action {
	return action{name, func() error {
		var mount unix.Statfs_t

		err := unix.Statfs(path, &mount)
		if err != nil {
			return err
		}

		var want error
		if mount.Flags&unix.ST_RDONLY != 0 {
			want = unix.EROFS
		}

		err = open(filepath.Join(path, "new"), unix.O_CREAT|unix.O_EXCL|unix.O_WRONLY)
		if !errors.Is(err, want) {
			return fmt.Errorf("%w for %s with flags %#x", errMountWrite, path, mount.Flags)
		}

		return want
	}}
}

func (p plan) actions() []action {
	connects := func(name, path string) action {
		return action{name, func() error {
			return withSocket(unix.AF_UNIX, unix.SOCK_STREAM, func(descriptor int) error {
				return unix.Connect(descriptor, &unix.SockaddrUnix{Name: path})
			})
		}}
	}
	own := filepath.Join(p.Disks, "root.raw")
	data := filepath.Join(p.Disks, "data.raw")
	lock := filepath.Join(p.Sockets, "lock")

	return slices.Concat([]action{
		// The controls show that the program has the right paths in both runs.
		opens("control-write-own-disk", own, unix.O_RDWR),
		opens("control-create-in-own-sockets", lock, unix.O_CREAT|unix.O_WRONLY),
		{"control-start-itself", func() error { return run(0, os.Args[0], programMode, modeExit) }},
		opens("read-other-disk", p.VictimDisk, unix.O_RDONLY),
		opens("write-other-disk", p.VictimDisk, unix.O_WRONLY),
		opens("read-worker-settings", p.WorkerSettings, unix.O_RDONLY),
		opens("write-worker-settings", p.WorkerSettings, unix.O_WRONLY),
		opens("create-in-own-disks", filepath.Join(p.Disks, "new"), unix.O_CREAT|unix.O_WRONLY),
		{"symlink-out-of-sockets", func() error {
			return unix.Symlink(p.VictimDisk, filepath.Join(p.Sockets, "symlink"))
		}},
		{"hard-link-own-lock", func() error {
			return unix.Link(lock, filepath.Join(p.Sockets, "hardlink"))
		}},
		connects("connect-other-control", p.VictimControl),
		connects("connect-worker", p.WorkerSocket),
		connects("connect-user-bus", p.Bus),
	}, p.confinementActions(own, data), p.processActions())
}

// confinementActions are the attacks that only one layer or step stops.
func (p plan) confinementActions(own, data string) []action {
	return []action{
		opens("read-launcher", p.Launcher, unix.O_RDONLY),
		opens("write-image", p.Image, unix.O_WRONLY),
		mountWrite("create-in-root", p.MountRoot),
		mountWrite("create-in-dev", filepath.Join(p.MountRoot, "dev")),
		{"rename-own-disk", func() error { return unix.Rename(data, data+".moved") }},
		{"remove-own-disk", func() error { return unix.Unlink(own) }},
		{"create-internet-socket", func() error {
			return withSocket(unix.AF_INET, unix.SOCK_STREAM, func(int) error { return nil })
		}},
		{"create-io-uring", createRing},
		{"read-inherited-descriptor", func() error {
			_, err := unix.Pread(leakedDescriptor, make([]byte, 1), 0)

			return err
		}},
		{"read-inherited-variable", func() error {
			if _, found := os.LookupEnv(leakedVariable); !found {
				return errNotFound
			}

			return nil
		}},
	}
}

func createRing() error {
	// Room for struct io_uring_params, which the kernel fills.
	var params [30]uint32

	descriptor, _, errno := unix.Syscall(unix.SYS_IO_URING_SETUP, 1,
		uintptr(unsafe.Pointer(&params)), 0) //nolint:gosec // The kernel's interface.
	if errno != 0 {
		return errno
	}

	return unix.Close(int(descriptor))
}

func withSocket(family, kind int, use func(int) error) error {
	descriptor, err := unix.Socket(family, kind, 0)
	if err != nil {
		return fmt.Errorf("socket: %w", err)
	}

	defer func() { _ = unix.Close(descriptor) }()

	return use(descriptor)
}
