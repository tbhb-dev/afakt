// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

package proxysandbox

import "golang.org/x/sys/unix"

const (
	arch      = unix.AUDIT_ARCH_X86_64
	sysStatAt = unix.SYS_NEWFSTATAT
	// x32Bit marks the second table of system calls of amd64.
	x32Bit = 0x40000000
)

func archCalls() []uintptr { return []uintptr{unix.SYS_EPOLL_WAIT} }

// secondTable ends the process on any call of the x32 table.
func secondTable() []unix.SockFilter {
	return []unix.SockFilter{
		jump(unix.BPF_JMP|unix.BPF_JGE|unix.BPF_K, x32Bit, 0, 1),
		statement(give, kill),
	}
}
