// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sockets

import "syscall"

// Unix answers this with poll, which golang.org/x/sys/windows doesn't offer, and
// afakt runs no workload on Windows yet. A caller there learns of a closed end
// from its next read or write.
func hungUp(syscall.RawConn) bool { return false }
