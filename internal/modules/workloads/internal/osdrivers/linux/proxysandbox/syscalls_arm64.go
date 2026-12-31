// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

package proxysandbox

import "golang.org/x/sys/unix"

const (
	arch      = unix.AUDIT_ARCH_AARCH64
	sysStatAt = unix.SYS_FSTATAT
)

// arm64 has no epoll_wait: Go waits with epoll_pwait.
func archCalls() []uintptr { return nil }

// arm64 has one table of system calls.
func secondTable() []unix.SockFilter { return nil }
