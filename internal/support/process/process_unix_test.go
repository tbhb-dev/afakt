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

func TestPaused(t *testing.T) {
	t.Parallel()

	child := command(t, sleeper)
	check(t, child.Start())

	if process.Paused(t.Context(), child.Process.Pid) {
		t.Error("a process that runs counts as paused")
	}

	check(t, child.Process.Signal(syscall.SIGSTOP))

	for range 100 { // The system may stop it a moment after the signal.
		if process.Paused(t.Context(), child.Process.Pid) {
			return
		}
	}

	t.Error("a process that a signal stopped doesn't count as paused")
}

func TestGroup(t *testing.T) {
	t.Parallel()

	child := command(t, parent)
	process.Group(child)

	grandchild, err := strconv.Atoi(startParent(t, child)())
	check(t, err)
	check(t, child.Cancel())
	waitGone(t, grandchild)

	_ = child.Wait()
	check(t, process.KillGroup(child.Process.Pid))
}
