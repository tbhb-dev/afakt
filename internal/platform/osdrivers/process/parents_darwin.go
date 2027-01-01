// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process

import (
	"bytes"
	"encoding/binary"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// From <sys/proc_info.h>: what proc_pidinfo and proc_pidpath of libproc ask for.
const (
	pidInfoCall  = 2  // PROC_INFO_CALL_PIDINFO
	pidPath      = 11 // PROC_PIDPATHINFO
	shortBSDInfo = 13 // PROC_PIDT_SHORTBSDINFO
	maxPath      = 4096
)

func reader() func(int) (entry, bool) { return procEntry }

// procEntry reads a process through libproc's system call, which Codex's sandbox allows.
func procEntry(pid int) (entry, bool) {
	// A proc_bsdshortinfo: the parent's ID at byte 4, and the name at byte 16.
	var info [64]byte

	if !procInfo(pid, shortBSDInfo, info[:]) {
		return entry{parent: 0, names: nil, started: 0}, false
	}

	var file [maxPath]byte

	// Without the path, the process still has its other names.
	procInfo(pid, pidPath, file[:])

	// The name and the path are those of the file that runs, so of a link's target.
	path, first := startedWith(pid)

	parent := int(binary.NativeEndian.Uint32(info[4:]))
	names := named(text(info[16:32]), base(path), base(first), base(text(file[:])))

	return entry{parent: parent, names: names, started: 0}, true
}

func procInfo(pid, flavor int, buffer []byte) bool {
	_, _, errno := syscall.Syscall6(syscall.SYS_PROC_INFO, pidInfoCall, uintptr(pid),
		uintptr(flavor), 0, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))

	return errno == 0
}

// startedWith returns the path and the first argument that the process started with,
// which keep the name of a link. Codex's sandbox refuses this, so the walk does without
// them there.
func startedWith(pid int) (string, string) {
	// The count of arguments, the path, zeros, and then the arguments.
	args, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil || len(args) < 4 {
		return "", ""
	}

	path, rest, _ := bytes.Cut(args[4:], []byte{0})

	return string(path), text(bytes.TrimLeft(rest, "\x00"))
}

// text returns the bytes before the first zero.
func text(all []byte) string {
	before, _, _ := bytes.Cut(all, []byte{0})

	return string(before)
}
