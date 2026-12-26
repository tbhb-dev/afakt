// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

package vmsandbox

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// The numbers of the system calls that the filter names, on amd64 and on arm64.
// unix.SYS_* holds only those of the machine that compiles it, so they're written
// out here. syscalls_amd64.go and syscalls_arm64.go check them against it.
const (
	amd64IOUringSetup, arm64IOUringSetup         = 425, 425
	amd64IOUringEnter, arm64IOUringEnter         = 426, 426
	amd64IOUringRegister, arm64IOUringRegister   = 427, 427
	amd64Ptrace, arm64Ptrace                     = 101, 117
	amd64ProcessVMReadv, arm64ProcessVMReadv     = 310, 270
	amd64ProcessVMWritev, arm64ProcessVMWritev   = 311, 271
	amd64PidfdGetfd, arm64PidfdGetfd             = 438, 438
	amd64PidfdOpen, arm64PidfdOpen               = 434, 434
	amd64Kcmp, arm64Kcmp                         = 312, 272
	amd64PidfdSendSignal, arm64PidfdSendSignal   = 424, 424
	amd64Linkat, arm64Linkat                     = 265, 37
	amd64Symlinkat, arm64Symlinkat               = 266, 36
	amd64Unshare, arm64Unshare                   = 272, 97
	amd64Setns, arm64Setns                       = 308, 268
	amd64Clone3, arm64Clone3                     = 435, 435
	amd64Clone, arm64Clone                       = 56, 220
	amd64Socket, arm64Socket                     = 41, 198
	amd64Socketpair, arm64Socketpair             = 53, 199
	amd64Kill, arm64Kill                         = 62, 129
	amd64Tgkill, arm64Tgkill                     = 234, 131
	amd64RtSigqueueinfo, arm64RtSigqueueinfo     = 129, 138
	amd64RtTgsigqueueinfo, arm64RtTgsigqueueinfo = 297, 240
	// Only amd64 keeps these two.
	amd64Link, amd64Symlink = 86, 88
)

// syscalls is what the filter has to know about one architecture.
type syscalls struct {
	arch   uint32
	denied []uint32 // The calls that get EPERM whatever their arguments.

	clone3, clone, socket, socketpair, kill, tgkill, rtSigqueueinfo, rtTgsigqueueinfo uint32
}

func syscallsOf(goarch string) (syscalls, error) {
	switch goarch {
	case "amd64":
		return syscalls{
			arch: unix.AUDIT_ARCH_X86_64,
			denied: []uint32{
				amd64IOUringSetup, amd64IOUringEnter, amd64IOUringRegister,
				amd64Ptrace, amd64ProcessVMReadv, amd64ProcessVMWritev,
				amd64PidfdGetfd, amd64PidfdOpen, amd64Kcmp, amd64PidfdSendSignal,
				amd64Linkat, amd64Symlinkat, amd64Unshare, amd64Setns, amd64Link, amd64Symlink,
			},
			clone3: amd64Clone3, clone: amd64Clone,
			socket: amd64Socket, socketpair: amd64Socketpair,
			kill: amd64Kill, tgkill: amd64Tgkill,
			rtSigqueueinfo: amd64RtSigqueueinfo, rtTgsigqueueinfo: amd64RtTgsigqueueinfo,
		}, nil
	case "arm64":
		return syscalls{
			arch: unix.AUDIT_ARCH_AARCH64,
			denied: []uint32{
				arm64IOUringSetup, arm64IOUringEnter, arm64IOUringRegister,
				arm64Ptrace, arm64ProcessVMReadv, arm64ProcessVMWritev,
				arm64PidfdGetfd, arm64PidfdOpen, arm64Kcmp, arm64PidfdSendSignal,
				arm64Linkat, arm64Symlinkat, arm64Unshare, arm64Setns,
			},
			clone3: arm64Clone3, clone: arm64Clone,
			socket: arm64Socket, socketpair: arm64Socketpair,
			kill: arm64Kill, tgkill: arm64Tgkill,
			rtSigqueueinfo: arm64RtSigqueueinfo, rtTgsigqueueinfo: arm64RtTgsigqueueinfo,
		}, nil
	default:
		return syscalls{}, fmt.Errorf("seccomp: architecture %q: %w", goarch, unix.ENOTSUP)
	}
}
