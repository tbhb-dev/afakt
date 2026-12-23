// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

package vmsandbox

import (
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Offsets into struct seccomp_data. Argument words are little-endian.
const (
	seccompNumber = 0
	seccompArch   = 4
	seccompArg0   = 16
)

// x32Bit marks the second system call table of amd64, which the filter refuses whole.
const x32Bit = 0x40000000

// The link and symlink calls that only amd64 keeps.
const (
	amd64Link    = 86
	amd64Symlink = 88
)

const (
	bpfLoad   = unix.BPF_LD | unix.BPF_W | unix.BPF_ABS
	bpfEqual  = unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K
	bpfAtMost = unix.BPF_JMP | unix.BPF_JGE | unix.BPF_K
	bpfReturn = unix.BPF_RET | unix.BPF_K
	bpfAnyOf  = unix.BPF_JMP | unix.BPF_JSET | unix.BPF_K
	denyEPERM = unix.SECCOMP_RET_ERRNO | uint32(unix.EPERM)
	// An unknown system call, which makes a C library fall back to an older one.
	denyENOSYS = unix.SECCOMP_RET_ERRNO | uint32(unix.ENOSYS)
)

// The flags of clone that make a new namespace. CLONE_NEWTIME isn't one: clone
// reads that bit as part of the exit signal.
const namespaceFlags = unix.CLONE_NEWNS | unix.CLONE_NEWCGROUP | unix.CLONE_NEWUTS |
	unix.CLONE_NEWIPC | unix.CLONE_NEWUSER | unix.CLONE_NEWPID | unix.CLONE_NEWNET

func applySeccomp() error {
	filter, err := seccompFilter(runtime.GOARCH, unix.Getpid())
	if err != nil {
		return err
	}

	err = unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0)
	if err != nil {
		return fmt.Errorf("seccomp: set no_new_privs: %w", err)
	}

	program := unix.SockFprog{
		Len:    uint16(len(filter)), //nolint:gosec // The filter has a few dozen instructions.
		Filter: &filter[0],
	}

	//nolint:gosec // The system call takes a pointer to the program.
	_, _, errno := unix.Syscall(unix.SYS_SECCOMP, unix.SECCOMP_SET_MODE_FILTER, 0,
		uintptr(unsafe.Pointer(&program)))
	if errno != 0 {
		return fmt.Errorf("seccomp: load the filter: %w", errno)
	}

	return nil
}

// seccompFilter builds the outer filter for the process pid. It refuses with
// EPERM: sockets other than Unix sockets, io_uring, tracing, new links, new
// namespaces, and signals to any other process. It refuses clone3 whole, as
// unknown, because a filter can't read the flags that it takes in memory; musl
// and glibc then make threads and processes with clone. tkill names a thread, not a process, so
// Landlock's signal scope confines it instead; musl needs it for its threads.
func seccompFilter(goarch string, pid int) ([]unix.SockFilter, error) {
	denied := []uint32{
		unix.SYS_IO_URING_SETUP, unix.SYS_IO_URING_ENTER, unix.SYS_IO_URING_REGISTER,
		unix.SYS_PTRACE, unix.SYS_PROCESS_VM_READV, unix.SYS_PROCESS_VM_WRITEV,
		unix.SYS_PIDFD_GETFD, unix.SYS_KCMP, unix.SYS_PIDFD_SEND_SIGNAL,
		unix.SYS_LINKAT, unix.SYS_SYMLINKAT, unix.SYS_UNSHARE,
	}

	var arch uint32

	switch goarch {
	case "amd64":
		arch = unix.AUDIT_ARCH_X86_64

		denied = append(denied, amd64Link, amd64Symlink)
	case "arm64":
		arch = unix.AUDIT_ARCH_AARCH64
	default:
		return nil, fmt.Errorf("seccomp: architecture %q: %w", goarch, unix.ENOTSUP)
	}

	filter := []unix.SockFilter{
		statement(bpfLoad, seccompArch),
		jump(bpfEqual, arch, 1, 0),
		statement(bpfReturn, unix.SECCOMP_RET_KILL_PROCESS),
		statement(bpfLoad, seccompNumber),
	}

	if goarch == "amd64" {
		filter = append(filter, jump(bpfAtMost, x32Bit, 0, 1), statement(bpfReturn, denyEPERM))
	}

	for _, number := range denied {
		filter = append(filter, jump(bpfEqual, number, 0, 1), statement(bpfReturn, denyEPERM))
	}

	filter = append(filter, jump(bpfEqual, unix.SYS_CLONE3, 0, 1), statement(bpfReturn, denyENOSYS))
	filter = append(filter, without(unix.SYS_CLONE, namespaceFlags)...)

	self := uint32(pid) //nolint:gosec // A process ID fits in 32 bits.

	filter = append(filter, onlyWith(unix.SYS_SOCKET, unix.AF_UNIX)...)
	filter = append(filter, onlyWith(unix.SYS_SOCKETPAIR, unix.AF_UNIX)...)
	filter = append(filter, onlyWith(unix.SYS_KILL, self)...)
	filter = append(filter, onlyWith(unix.SYS_TGKILL, self)...)
	filter = append(filter, onlyWith(unix.SYS_RT_SIGQUEUEINFO, self)...)
	filter = append(filter, onlyWith(unix.SYS_RT_TGSIGQUEUEINFO, self)...)

	return append(filter, statement(bpfReturn, unix.SECCOMP_RET_ALLOW)), nil
}

// onlyWith allows the system call only with one value of its first argument.
func onlyWith(number, arg0 uint32) []unix.SockFilter {
	const skip = 4 // The instructions below the first one.

	return []unix.SockFilter{
		jump(bpfEqual, number, 0, skip),
		statement(bpfLoad, seccompArg0),
		jump(bpfEqual, arg0, 1, 0),
		statement(bpfReturn, denyEPERM),
		statement(bpfReturn, unix.SECCOMP_RET_ALLOW),
	}
}

// without refuses the system call with any of these bits in its first argument.
func without(number, bits uint32) []unix.SockFilter {
	const skip = 4 // The instructions below the first one.

	return []unix.SockFilter{
		jump(bpfEqual, number, 0, skip),
		statement(bpfLoad, seccompArg0),
		jump(bpfAnyOf, bits, 0, 1),
		statement(bpfReturn, denyEPERM),
		statement(bpfReturn, unix.SECCOMP_RET_ALLOW),
	}
}

func statement(code uint16, k uint32) unix.SockFilter {
	return unix.SockFilter{Code: code, Jt: 0, Jf: 0, K: k}
}

func jump(code uint16, k uint32, ifTrue, ifFalse uint8) unix.SockFilter {
	return unix.SockFilter{Code: code, Jt: ifTrue, Jf: ifFalse, K: k}
}
