// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

package vmsandbox

import "golang.org/x/sys/unix"

// Any index but 0 doesn't compile, so each line checks one number of syscalls.go
// against the kernel's.
func _() {
	var same [1]struct{}

	_ = same[arm64IOUringSetup-unix.SYS_IO_URING_SETUP]
	_ = same[arm64IOUringEnter-unix.SYS_IO_URING_ENTER]
	_ = same[arm64IOUringRegister-unix.SYS_IO_URING_REGISTER]
	_ = same[arm64Ptrace-unix.SYS_PTRACE]
	_ = same[arm64ProcessVMReadv-unix.SYS_PROCESS_VM_READV]
	_ = same[arm64ProcessVMWritev-unix.SYS_PROCESS_VM_WRITEV]
	_ = same[arm64PidfdGetfd-unix.SYS_PIDFD_GETFD]
	_ = same[arm64Kcmp-unix.SYS_KCMP]
	_ = same[arm64PidfdSendSignal-unix.SYS_PIDFD_SEND_SIGNAL]
	_ = same[arm64Linkat-unix.SYS_LINKAT]
	_ = same[arm64Symlinkat-unix.SYS_SYMLINKAT]
	_ = same[arm64Unshare-unix.SYS_UNSHARE]
	_ = same[arm64Clone3-unix.SYS_CLONE3]
	_ = same[arm64Clone-unix.SYS_CLONE]
	_ = same[arm64Socket-unix.SYS_SOCKET]
	_ = same[arm64Socketpair-unix.SYS_SOCKETPAIR]
	_ = same[arm64Kill-unix.SYS_KILL]
	_ = same[arm64Tgkill-unix.SYS_TGKILL]
	_ = same[arm64RtSigqueueinfo-unix.SYS_RT_SIGQUEUEINFO]
	_ = same[arm64RtTgsigqueueinfo-unix.SYS_RT_TGSIGQUEUEINFO]
}
