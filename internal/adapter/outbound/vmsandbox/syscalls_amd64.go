// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

package vmsandbox

import "golang.org/x/sys/unix"

// Any index but 0 doesn't compile, so each line checks one number of syscalls.go
// against the kernel's.
func _() {
	var same [1]struct{}

	_ = same[amd64IOUringSetup-unix.SYS_IO_URING_SETUP]
	_ = same[amd64IOUringEnter-unix.SYS_IO_URING_ENTER]
	_ = same[amd64IOUringRegister-unix.SYS_IO_URING_REGISTER]
	_ = same[amd64Ptrace-unix.SYS_PTRACE]
	_ = same[amd64ProcessVMReadv-unix.SYS_PROCESS_VM_READV]
	_ = same[amd64ProcessVMWritev-unix.SYS_PROCESS_VM_WRITEV]
	_ = same[amd64PidfdGetfd-unix.SYS_PIDFD_GETFD]
	_ = same[amd64Kcmp-unix.SYS_KCMP]
	_ = same[amd64PidfdSendSignal-unix.SYS_PIDFD_SEND_SIGNAL]
	_ = same[amd64Linkat-unix.SYS_LINKAT]
	_ = same[amd64Symlinkat-unix.SYS_SYMLINKAT]
	_ = same[amd64Unshare-unix.SYS_UNSHARE]
	_ = same[amd64Clone3-unix.SYS_CLONE3]
	_ = same[amd64Clone-unix.SYS_CLONE]
	_ = same[amd64Socket-unix.SYS_SOCKET]
	_ = same[amd64Socketpair-unix.SYS_SOCKETPAIR]
	_ = same[amd64Kill-unix.SYS_KILL]
	_ = same[amd64Tgkill-unix.SYS_TGKILL]
	_ = same[amd64RtSigqueueinfo-unix.SYS_RT_SIGQUEUEINFO]
	_ = same[amd64RtTgsigqueueinfo-unix.SYS_RT_TGSIGQUEUEINFO]
	_ = same[amd64Link-unix.SYS_LINK]
	_ = same[amd64Symlink-unix.SYS_SYMLINK]
}
