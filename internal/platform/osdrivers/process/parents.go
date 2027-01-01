// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process

import (
	"os"
	"slices"
)

// Parent is a process above this one.
type Parent struct {
	ID int
	// Names are what the process is known by: its name on the system, the one that it
	// started with, and that of its program's file, as far as the system tells them.
	// Windows' names come without .exe.
	Names []string
}

// mostParents is how many processes [Parents] returns at most.
const mostParents = 32

// entry is what a system tells about one process.
type entry struct {
	parent int
	names  []string
	// started is when the process started, on macOS and Windows, where the walk compares
	// it to find a new process that has a dead parent's ID. On Linux it's zero.
	started int64
}

// Parents returns the processes above this one, the nearest first, at most 32. It starts
// no other program. A process that's gone or can't be read ends the list, and so does a
// loop, so it never fails.
func Parents() []Parent { return walk(os.Getpid(), reader()) }

// walk follows the parents of self, as read tells them.
func walk(self int, read func(pid int) (entry, bool)) []Parent {
	var found []Parent

	seen := map[int]bool{self: true}

	for child, ok := read(self); ok && len(found) < mostParents; {
		next := child.parent
		if next <= 0 || seen[next] {
			break
		}

		above, readable := read(next)
		// A process that started after its child only has the ID of the parent.
		if !readable || above.started > child.started {
			break
		}

		found = append(found, Parent{ID: next, Names: above.names})
		seen[next], child = true, above
	}

	return found
}

// named returns the names that a system tells, without the empty ones and repeats.
func named(names ...string) []string {
	kept := make([]string, 0, len(names))

	for _, name := range names {
		if name != "" && !slices.Contains(kept, name) {
			kept = append(kept, name)
		}
	}

	return kept
}
