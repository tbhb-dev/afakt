// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

package proxysandbox

import (
	"errors"
	"fmt"
	"math"
	"os"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Tells the errortype analyzer that an errno is compared by value.
var _ error = syscall.Errno(0)

const (
	// landlockABI is the first one that restricts every thread of a process at once.
	landlockABI = 8
	// Every filesystem right of that ABI, from EXECUTE to IOCTL_DEV. No rule grants one.
	everyFileRight = unix.LANDLOCK_ACCESS_FS_IOCTL_DEV<<1 - 1
)

var errLandlockABI = errors.New(
	"the kernel's Landlock is too old for the sandbox, which needs Linux 7.0",
)

// Apply shuts every thread of the process in, for the rest of its life. With link, the process may also connect to
// Unix sockets.
//
//coverage:ignore The tries of this package run it in a process of its own, which the sandbox confines.
func Apply(link bool) error {
	prepare()

	// no_new_privs belongs to a thread, so all three steps run on one.
	runtime.LockOSThread()

	defer runtime.UnlockOSThread()

	err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0)
	if err != nil {
		return fmt.Errorf("set no_new_privs: %w", err)
	}

	err = landlock()
	if err != nil {
		return err
	}

	return seccomp(filter(processID(), link))
}

// processID is this process's number, which the kernel keeps below 2 to the power of 22.
//
//coverage:ignore The tries of this package run it in a process of its own, which the sandbox confines.
func processID() uint32 {
	pid := os.Getpid()
	if pid < 0 || pid > math.MaxInt32 {
		return 0 // No process has it, so the filter would end this one on its first signal.
	}

	return uint32(pid)
}

// prepare does what Go would otherwise do later with a system call outside the list.
//
//coverage:ignore The tries of this package run it in a process of its own, which the sandbox confines.
func prepare() {
	// The first use of local time opens /etc/localtime.
	_, _ = time.Now().Zone()
	// This ends the runtime's reading of the cgroup's processor limit, once a second.
	runtime.GOMAXPROCS(runtime.GOMAXPROCS(0))
}

// landlock handles every file right, TCP bind and both scopes, and grants nothing. TCP connect isn't handled, so
// Landlock doesn't refuse it. The calling thread must have no_new_privs.
//
//coverage:ignore The tries of this package run it in a process of its own, which the sandbox confines.
func landlock() error {
	abi, _, errno := unix.Syscall(
		unix.SYS_LANDLOCK_CREATE_RULESET,
		0,
		0,
		unix.LANDLOCK_CREATE_RULESET_VERSION,
	)
	if errno != 0 {
		return fmt.Errorf("%w: %w", errLandlockABI, errno)
	}

	if abi < landlockABI {
		return fmt.Errorf("%w: it has ABI %d, not %d", errLandlockABI, abi, landlockABI)
	}

	attr := unix.LandlockRulesetAttr{
		Handled_access_fs:  everyFileRight,
		Handled_access_net: unix.LANDLOCK_ACCESS_NET_BIND_TCP,
		Scoped:             unix.LANDLOCK_SCOPE_ABSTRACT_UNIX_SOCKET | unix.LANDLOCK_SCOPE_SIGNAL,
		// No denial is kept out of the audit log.
		Quiet_access_fs: 0, Quiet_access_net: 0, Quiet_scoped: 0,
	}

	//nolint:gosec // Landlock reads the attributes through the pointer it gets.
	ruleset, _, errno := unix.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET,
		uintptr(unsafe.Pointer(&attr)), unsafe.Sizeof(attr), 0)
	if errno != 0 {
		return fmt.Errorf("create the Landlock ruleset: %w", errno)
	}

	defer func() { _ = unix.Close(int(ruleset)) }()

	_, _, errno = unix.Syscall(
		unix.SYS_LANDLOCK_RESTRICT_SELF,
		ruleset,
		unix.LANDLOCK_RESTRICT_SELF_TSYNC,
		0,
	)
	if errno != 0 {
		return fmt.Errorf("apply Landlock: %w", errno)
	}

	return nil
}

// seccomp installs the filter on every thread.
//
//coverage:ignore The tries of this package run it in a process of its own, which the sandbox confines.
func seccomp(instructions []unix.SockFilter) error {
	var count uint16

	for range instructions {
		count++
	}

	program := unix.SockFprog{
		Len:    count,
		Filter: &instructions[0],
	}

	//nolint:gosec // Seccomp reads the filter through the pointer it gets.
	thread, _, errno := unix.Syscall(unix.SYS_SECCOMP, unix.SECCOMP_SET_MODE_FILTER,
		unix.SECCOMP_FILTER_FLAG_TSYNC, uintptr(unsafe.Pointer(&program)))

	runtime.KeepAlive(instructions)

	if errno != 0 {
		return fmt.Errorf("load the seccomp filter: %w", errno)
	}

	if thread != 0 {
		return fmt.Errorf(
			"load the seccomp filter: thread %d can't take it: %w",
			thread,
			unix.ESRCH,
		)
	}

	return nil
}
