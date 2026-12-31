// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin

package proxysandbox

import (
	"errors"
	"fmt"
	"net/netip"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Tells the errortype analyzer that an errno is compared by value.
var _ error = syscall.Errno(0)

var errRefused = errors.New("sandbox_init refused the workload proxy's sandbox")

// sandbox_init is called as golang.org/x/sys/unix calls the system's library, so that the program needs no cgo.
//
//go:cgo_import_dynamic libc_sandbox_init sandbox_init "/usr/lib/libSystem.B.dylib"

// The address of the trampoline that jumps to sandbox_init, in sandbox_darwin.s.
var sandboxInitAddress uintptr

//go:linkname syscallSyscall syscall.syscall
func syscallSyscall(
	function, first, second, third uintptr,
) (result, unused uintptr, err syscall.Errno)

// Apply shuts the process in, for the rest of its life. A link that isn't empty is the path of the server's socket,
// which the process may still connect to, at the path that [Resolve] returns. It may also still ask each of
// nameServers, over TCP and UDP, also one on this Mac. own holds the Mac's addresses, each with its network.
func Apply(link string, nameServers []netip.AddrPort, own []netip.Prefix) error {
	text, err := profile(link, nameServers, own)
	if err != nil {
		return err
	}

	terminated, err := unix.BytePtrFromString(text)
	if err != nil {
		return fmt.Errorf("pass the sandbox's profile: %w", err)
	}

	var message *byte

	result, _, errno := syscallSyscall(sandboxInitAddress, uintptr(unsafe.Pointer(terminated)), 0,
		uintptr(unsafe.Pointer(&message)))
	runtime.KeepAlive(terminated)

	if int32(result) == 0 { // The call returns a C int.
		return nil
	}

	// The process ends on this error, so the message isn't freed.
	why := errno.Error()
	if message != nil {
		why = unix.BytePtrToString(message)
	}

	return fmt.Errorf("%w: %s", errRefused, why)
}
