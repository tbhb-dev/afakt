// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

package vmsandbox

import "golang.org/x/sys/unix"

type same [1]struct{}

// Any index but 0 doesn't compile, so each line checks one number of syscalls.go
// against the kernel's.
var _ = [...]struct{}{
	same{}[arm64IOUringSetup-unix.SYS_IO_URING_SETUP],
	same{}[arm64IOUringEnter-unix.SYS_IO_URING_ENTER],
	same{}[arm64IOUringRegister-unix.SYS_IO_URING_REGISTER],
	same{}[arm64Ptrace-unix.SYS_PTRACE],
	same{}[arm64ProcessVMReadv-unix.SYS_PROCESS_VM_READV],
	same{}[arm64ProcessVMWritev-unix.SYS_PROCESS_VM_WRITEV],
	same{}[arm64PidfdGetfd-unix.SYS_PIDFD_GETFD],
	same{}[arm64PidfdOpen-unix.SYS_PIDFD_OPEN],
	same{}[arm64Kcmp-unix.SYS_KCMP],
	same{}[arm64PidfdSendSignal-unix.SYS_PIDFD_SEND_SIGNAL],
	same{}[arm64Linkat-unix.SYS_LINKAT],
	same{}[arm64Symlinkat-unix.SYS_SYMLINKAT],
	same{}[arm64Unshare-unix.SYS_UNSHARE],
	same{}[arm64Setns-unix.SYS_SETNS],
	same{}[arm64Clone3-unix.SYS_CLONE3],
	same{}[arm64Clone-unix.SYS_CLONE],
	same{}[arm64Socket-unix.SYS_SOCKET],
	same{}[arm64Socketpair-unix.SYS_SOCKETPAIR],
	same{}[arm64Kill-unix.SYS_KILL],
	same{}[arm64Tgkill-unix.SYS_TGKILL],
	same{}[arm64RtSigqueueinfo-unix.SYS_RT_SIGQUEUEINFO],
	same{}[arm64RtTgsigqueueinfo-unix.SYS_RT_TGSIGQUEUEINFO],
}
