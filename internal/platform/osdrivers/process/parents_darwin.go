// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process

import (
	"bytes"
	"strings"

	"golang.org/x/sys/unix"
)

func reader() func(int) (entry, bool) { return procEntry }

// procEntry reads a process with sysctl.
func procEntry(pid int) (entry, bool) {
	found, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return entry{parent: 0, names: nil, started: 0}, false
	}

	// The name of the system is that of the file that runs, so of a link's target, cut to
	// 16 bytes. The path and the first argument keep the name of a link.
	path, first := startedWith(pid)
	names := named(text(found.Proc.P_comm[:]), base(path), base(first))
	started := found.Proc.P_starttime.Nano()

	return entry{parent: int(found.Eproc.Ppid), names: names, started: started}, true
}

// startedWith returns the path and the first argument that the process started with, and
// nothing if the system refuses to tell them.
func startedWith(pid int) (string, string) {
	// The result also holds the process's variables: keep only the path and first argument.
	args, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return "", ""
	}

	return pathAndFirst(args)
}

// pathAndFirst reads the count of arguments, the path, zeros, and then the arguments and
// the variables.
func pathAndFirst(args []byte) (string, string) {
	const count = 4 // The count's bytes.

	if len(args) < count {
		return "", ""
	}

	path, rest, _ := bytes.Cut(args[count:], []byte{0})
	first := text(bytes.TrimLeft(rest, "\x00"))

	// An empty first argument looks like more zeros, so what follows them can be a
	// variable.
	if strings.Contains(first, "=") {
		first = ""
	}

	return string(path), first
}

// text returns the bytes before the first zero.
func text(all []byte) string {
	before, _, _ := bytes.Cut(all, []byte{0})

	return string(before)
}
