// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

package vmsandbox

import "golang.org/x/sys/unix"

type same [1]struct{}

// Any index but 0 doesn't compile, so each line checks one number of syscalls.go
// against the kernel's.
var _ = [...]struct{}{
	same{}[amd64IOUringSetup-unix.SYS_IO_URING_SETUP],
	same{}[amd64IOUringEnter-unix.SYS_IO_URING_ENTER],
	same{}[amd64IOUringRegister-unix.SYS_IO_URING_REGISTER],
	same{}[amd64Ptrace-unix.SYS_PTRACE],
	same{}[amd64ProcessVMReadv-unix.SYS_PROCESS_VM_READV],
	same{}[amd64ProcessVMWritev-unix.SYS_PROCESS_VM_WRITEV],
	same{}[amd64PidfdGetfd-unix.SYS_PIDFD_GETFD],
	same{}[amd64PidfdOpen-unix.SYS_PIDFD_OPEN],
	same{}[amd64Kcmp-unix.SYS_KCMP],
	same{}[amd64PidfdSendSignal-unix.SYS_PIDFD_SEND_SIGNAL],
	same{}[amd64Linkat-unix.SYS_LINKAT],
	same{}[amd64Symlinkat-unix.SYS_SYMLINKAT],
	same{}[amd64Unshare-unix.SYS_UNSHARE],
	same{}[amd64Setns-unix.SYS_SETNS],
	same{}[amd64Clone3-unix.SYS_CLONE3],
	same{}[amd64Clone-unix.SYS_CLONE],
	same{}[amd64Socket-unix.SYS_SOCKET],
	same{}[amd64Socketpair-unix.SYS_SOCKETPAIR],
	same{}[amd64Kill-unix.SYS_KILL],
	same{}[amd64Tgkill-unix.SYS_TGKILL],
	same{}[amd64RtSigqueueinfo-unix.SYS_RT_SIGQUEUEINFO],
	same{}[amd64RtTgsigqueueinfo-unix.SYS_RT_TGSIGQUEUEINFO],
	same{}[amd64Link-unix.SYS_LINK],
	same{}[amd64Symlink-unix.SYS_SYMLINK],
}
