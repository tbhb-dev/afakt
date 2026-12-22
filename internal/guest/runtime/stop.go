// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime

import (
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	// termGrace is what a process has to end after TERM. A save has
	// rpc.SaveLimit in all, and a host from before that limit allows 1 second.
	termGrace = 500 * time.Millisecond
	// killWait is how long killed processes have to leave their cgroups.
	killWait = time.Second
)

// StopContainers ends every process in every container, including the commands
// that exec started. It sends TERM, then kills what's left after a short wait.
// root is the cgroup file system. Only containers have a cgroup below it: PID 1
// and its daemons stay in the root cgroup.
func StopContainers(root string) {
	for _, pid := range members(root) {
		process, err := os.FindProcess(pid)
		if err == nil {
			_ = process.Signal(syscall.SIGTERM) // It fails once the process has ended.
		}
	}

	if emptied(root, termGrace) {
		return
	}

	// cgroup.kill takes the whole subtree at once, so a fork can't slip past.
	groups, _ := os.ReadDir(root)
	for _, group := range groups {
		if group.IsDir() {
			_ = os.WriteFile(filepath.Join(root, group.Name(), "cgroup.kill"), []byte("1"), private)
		}
	}

	emptied(root, killWait)
}

// emptied waits up to limit for every container process to end.
func emptied(root string, limit time.Duration) bool {
	for deadline := time.Now().Add(limit); len(members(root)) > 0; time.Sleep(eventPoll) {
		if time.Now().After(deadline) {
			return false
		}
	}

	return true
}

// members lists the processes in the cgroups below root. A cgroup can vanish
// during the walk, so errors are skipped.
func members(root string) []int {
	var pids []int

	_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.Name() != "cgroup.procs" || filepath.Dir(path) == root {
			return nil //nolint:nilerr // Keep walking.
		}

		data, _ := os.ReadFile(path) //nolint:gosec // A file in the cgroup file system.
		for _, field := range strings.Fields(string(data)) {
			pid, err := strconv.Atoi(field)
			if err == nil && pid > 1 {
				pids = append(pids, pid)
			}
		}

		return nil
	})

	return pids
}
