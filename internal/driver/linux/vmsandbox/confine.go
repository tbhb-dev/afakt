// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

package vmsandbox

import (
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	// The first descriptor after standard input, output and error.
	firstInherited = 3

	fsRead  = unix.LANDLOCK_ACCESS_FS_READ_FILE
	fsWrite = fsRead | unix.LANDLOCK_ACCESS_FS_WRITE_FILE | unix.LANDLOCK_ACCESS_FS_TRUNCATE
	fsList  = unix.LANDLOCK_ACCESS_FS_READ_DIR

	// Filesystem rights through Landlock ABI 5. A right that no rule grants is denied.
	fsAll = fsWrite | fsList | unix.LANDLOCK_ACCESS_FS_EXECUTE |
		unix.LANDLOCK_ACCESS_FS_REMOVE_DIR | unix.LANDLOCK_ACCESS_FS_REMOVE_FILE |
		unix.LANDLOCK_ACCESS_FS_MAKE_CHAR | unix.LANDLOCK_ACCESS_FS_MAKE_DIR |
		unix.LANDLOCK_ACCESS_FS_MAKE_REG | unix.LANDLOCK_ACCESS_FS_MAKE_SOCK |
		unix.LANDLOCK_ACCESS_FS_MAKE_FIFO | unix.LANDLOCK_ACCESS_FS_MAKE_BLOCK |
		unix.LANDLOCK_ACCESS_FS_MAKE_SYM | unix.LANDLOCK_ACCESS_FS_REFER |
		unix.LANDLOCK_ACCESS_FS_IOCTL_DEV
)

type landlockRule struct {
	path   string
	access uint64
}

// mountRules covers what bubblewrap mounts from the host, below root.
func mountRules(root string) []landlockRule {
	return []landlockRule{
		{filepath.Join(root, sandboxBinary), fsRead | unix.LANDLOCK_ACCESS_FS_EXECUTE},
		{filepath.Join(root, sandboxImages), fsRead | fsList},
		// Existing disks only: nothing new is created or removed.
		{filepath.Join(root, sandboxDisks), fsWrite | fsList},
		// Cloud Hypervisor creates regular lock files next to its sockets.
		{
			filepath.Join(root, sandboxSockets),
			fsWrite | fsList | unix.LANDLOCK_ACCESS_FS_MAKE_SOCK |
				unix.LANDLOCK_ACCESS_FS_MAKE_REG | unix.LANDLOCK_ACCESS_FS_REMOVE_FILE,
		},
	}
}

func deviceRules() []landlockRule {
	return []landlockRule{
		{
			kvmDevice,
			fsRead | unix.LANDLOCK_ACCESS_FS_WRITE_FILE | unix.LANDLOCK_ACCESS_FS_IOCTL_DEV,
		},
		{"/dev/null", fsRead | unix.LANDLOCK_ACCESS_FS_WRITE_FILE},
		{"/dev/urandom", fsRead},
	}
}

// ConfineHypervisor applies the inner confinement layers to this process and
// executes the hypervisor in it. It runs inside bubblewrap, and returns only
// when nothing started.
func ConfineHypervisor(args []string) error {
	// Keep the calling thread locked from restriction through exec. The rules
	// use filesystem rights through ABI 5 and scopes from ABI 6. Components
	// that synchronize Landlock across threads need ABI 8.
	runtime.LockOSThread()

	err := confine(append(mountRules("/"), deviceRules()...))
	if err != nil {
		return err
	}

	err = unix.Exec(sandboxBinary, append([]string{sandboxBinary}, args...), []string{})

	return fmt.Errorf("hypervisor: execute: %w", err)
}

// confine applies every layer to the calling thread, or reports the first that failed.
func confine(rules []landlockRule) error {
	// Inherited descriptors close at exec. The Go runtime's stay usable until then.
	err := unix.CloseRange(firstInherited, math.MaxUint32, unix.CLOSE_RANGE_CLOEXEC)
	if err != nil {
		return fmt.Errorf("descriptors: close inherited: %w", err)
	}

	err = applyLandlock(rules)
	if err != nil {
		return err
	}

	return applySeccomp()
}

func applyLandlock(rules []landlockRule) error {
	err := checkLandlock()
	if err != nil {
		return err
	}

	attr := unix.LandlockRulesetAttr{
		Handled_access_fs: fsAll,
		Handled_access_net: unix.LANDLOCK_ACCESS_NET_BIND_TCP |
			unix.LANDLOCK_ACCESS_NET_CONNECT_TCP,
		Scoped: unix.LANDLOCK_SCOPE_ABSTRACT_UNIX_SOCKET | unix.LANDLOCK_SCOPE_SIGNAL,
		// ABI 7 accepts the trailing audit fields when they are zero.
		Quiet_access_fs: 0, Quiet_access_net: 0, Quiet_scoped: 0,
	}

	//nolint:gosec // The system call takes a pointer to its attributes.
	ruleset, _, errno := unix.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET,
		uintptr(unsafe.Pointer(&attr)), unsafe.Sizeof(attr), 0)
	if errno != 0 {
		return fmt.Errorf("landlock: create the ruleset: %w", errno)
	}

	defer func() { _ = unix.Close(int(ruleset)) }()

	for _, rule := range rules {
		err = addLandlockRule(ruleset, rule)
		if err != nil {
			return fmt.Errorf("landlock: allow %q: %w", rule.path, err)
		}
	}

	err = unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0)
	if err != nil {
		return fmt.Errorf("landlock: set no_new_privs: %w", err)
	}

	_, _, errno = unix.Syscall(unix.SYS_LANDLOCK_RESTRICT_SELF, ruleset, 0, 0)
	if errno != 0 {
		return fmt.Errorf("landlock: restrict: %w", errno)
	}

	return nil
}

func addLandlockRule(ruleset uintptr, rule landlockRule) error {
	parent, err := unix.Open(rule.path, unix.O_PATH|unix.O_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("open: %w", err)
	}

	defer func() { _ = unix.Close(parent) }()

	attr := unix.LandlockPathBeneathAttr{
		Allowed_access: rule.access,
		Parent_fd:      int32(parent), //nolint:gosec // A descriptor fits in 32 bits.
	}

	//nolint:gosec // The system call takes a pointer to its attributes.
	_, _, errno := unix.Syscall6(unix.SYS_LANDLOCK_ADD_RULE, ruleset,
		unix.LANDLOCK_RULE_PATH_BENEATH, uintptr(unsafe.Pointer(&attr)), 0, 0, 0)
	if errno != 0 {
		return fmt.Errorf("add rule: %w", errno)
	}

	return nil
}
