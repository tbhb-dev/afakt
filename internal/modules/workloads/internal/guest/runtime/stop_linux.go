// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// killWait is how long killed processes have to leave their cgroups.
const killWait = time.Second

var errSurvived = errors.New("killed processes still run")

// Held is what a stop has to know of a held container: the process ID of
// catatonit, its process 1, and those of the commands that catatonit has to
// outlast. The zero value is for a container with a main command, or for none.
type Held struct {
	Holder   int
	Commands []int
}

// processes are the processes of all containers.
type processes interface {
	list() []int
	terminate(pid int)
	kill()
}

// StopContainers ends every process in every container, including the commands
// that exec started. It sends TERM, then kills what's left after grace. The
// holder gets TERM only once the commands of held have ended or grace is over,
// because the kernel ends everything else in the container with it.
// root is the cgroup file system. Only containers have a cgroup below it: PID 1
// and its daemons stay in the root cgroup. It's an error if a process outlives
// the kill, because that one may still write.
func StopContainers(root string, grace time.Duration, held Held) error {
	return stop(cgroupTree(root), grace, held)
}

// stop is StopContainers. A process that starts later gets no TERM, such as a
// helper of a command's handler for it.
func stop(all processes, grace time.Duration, held Held) error {
	command := func(pid int) bool { return slices.Contains(held.Commands, pid) }
	pids := all.list()
	waiting := slices.ContainsFunc(pids, command) // Only a held container has some.

	for _, pid := range pids {
		if !waiting || pid != held.Holder {
			all.terminate(pid)
		}
	}

	deadline := time.Now().Add(grace) // for all of them, and only one

	for pids = all.list(); len(pids) > 0; pids = all.list() {
		over := !time.Now().Before(deadline)

		if waiting && (over || !slices.ContainsFunc(pids, command)) {
			waiting = false

			if slices.Contains(pids, held.Holder) {
				all.terminate(held.Holder)
			}

			continue
		}

		if over {
			all.kill()

			return gone(all)
		}

		time.Sleep(eventPoll)
	}

	return nil
}

// gone waits up to killWait for the killed processes to end.
func gone(all processes) error {
	for deadline := time.Now().Add(killWait); ; time.Sleep(eventPoll) {
		pids := all.list()

		switch {
		case len(pids) == 0:
			return nil
		case !time.Now().Before(deadline):
			return fmt.Errorf("%w: %v", errSurvived, pids)
		}
	}
}

// cgroupTree is the processes in the cgroups below a root.
type cgroupTree string

func (root cgroupTree) list() []int { return members(string(root)) }

func (cgroupTree) terminate(pid int) {
	process, err := os.FindProcess(pid)
	if err == nil {
		_ = process.Signal(syscall.SIGTERM) // It fails once the process has ended.
	}
}

// cgroup.kill takes a whole subtree at once, so a fork can't slip past.
func (root cgroupTree) kill() {
	groups, _ := os.ReadDir(string(root))
	for _, group := range groups {
		if group.IsDir() {
			file := filepath.Join(string(root), group.Name(), "cgroup.kill")
			_ = os.WriteFile(file, []byte("1"), private)
		}
	}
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
		for field := range strings.FieldsSeq(string(data)) {
			pid, err := strconv.Atoi(field)
			if err == nil && pid > 1 {
				pids = append(pids, pid)
			}
		}

		return nil
	})

	return pids
}
