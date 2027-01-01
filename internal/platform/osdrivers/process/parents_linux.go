// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func reader() func(int) (entry, bool) { return procEntry }

// procEntry reads a process from /proc. The name in stat is the last part of the path
// that started the program, so a link keeps its own name there, cut to 15 bytes.
func procEntry(pid int) (entry, bool) {
	var none entry

	dir := fmt.Sprintf("/proc/%d/", pid)

	stat, err := os.ReadFile(filepath.Clean(dir + "stat"))
	if err != nil {
		return none, false
	}

	// The name is in parentheses, and may itself hold any character.
	start, end := bytes.IndexByte(stat, '('), bytes.LastIndexByte(stat, ')')
	if start < 0 || end < start {
		return none, false
	}

	// The state, then the parent's ID.
	fields := bytes.Fields(stat[end+1:])
	if len(fields) <= 1 {
		return none, false
	}

	parent, err := strconv.Atoi(string(fields[1]))
	if err != nil {
		return none, false
	}

	// A process may lack these: a kernel thread has no command line, and the kernel
	// doesn't say which file another user's program is.
	line, _ := os.ReadFile(filepath.Clean(dir + "cmdline"))
	first, _, _ := bytes.Cut(line, []byte{0})
	file, _ := os.Readlink(dir + "exe")

	// The kernel marks the path of a file that an update has replaced.
	file = strings.TrimSuffix(file, " (deleted)")

	names := named(string(stat[start+1:end]), base(string(first)), base(file))

	return entry{parent: parent, names: names, started: 0}, true
}
