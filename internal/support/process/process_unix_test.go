// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package process_test

import (
	"os/exec"
	"strconv"
	"syscall"
	"testing"

	"go.tbhb.dev/afakt/internal/support/process"
)

func TestDetach(t *testing.T) {
	t.Parallel()

	for _, prepare := range [][]func(*exec.Cmd){
		{process.Detach},
		{process.Detach, process.Group},
		{process.Group, process.Detach},
	} {
		child := command(t, sleeper)
		for _, apply := range prepare {
			apply(child)
		}

		check(t, child.Start())

		group, err := syscall.Getpgid(child.Process.Pid)
		if err != nil || group != child.Process.Pid {
			t.Errorf("group %d, %v; want the child's own %d", group, err, child.Process.Pid)
		}
	}
}

func TestGroup(t *testing.T) {
	t.Parallel()

	child := command(t, parent)
	process.Group(child)

	grandchild, err := strconv.Atoi(startParent(t, child)())
	check(t, err)
	check(t, child.Cancel())
	waitGone(t, grandchild)
}

func TestResume(t *testing.T) {
	t.Parallel()

	child := command(t, sleeper)
	check(t, child.Start())
	check(t, child.Process.Signal(syscall.SIGSTOP))

	// Wait until it has stopped, so that the request to end stays pending.
	_, err := syscall.Wait4(child.Process.Pid, new(syscall.WaitStatus), syscall.WUNTRACED, nil)
	check(t, err)
	check(t, process.Terminate(child.Process))
	check(t, process.Resume(child.Process))
	// Only a process that runs again acts on the request.
	waitGone(t, child.Process.Pid)
}
