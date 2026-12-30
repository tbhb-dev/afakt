// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sockets

import "syscall"

// HungUp reports whether the client of the Unix socket behind raw has closed its
// end. It reads nothing, and a client that only closed its writing half is still
// there. It also reports a socket that's closed on this side. It always returns
// false on Windows.
func HungUp(raw syscall.RawConn) bool { return hungUp(raw) }
