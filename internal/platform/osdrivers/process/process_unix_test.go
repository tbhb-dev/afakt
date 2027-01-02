// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package process_test

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
)

// The group's leader has ended, and nobody has collected it yet. In the second case, a child of it
// still runs.
func TestKillGroupEnded(t *testing.T) {
	t.Parallel()

	for _, script := range []string{"echo 0", "sleep 60 >&- & echo $!"} {
		leader := exec.CommandContext(t.Context(), "/bin/sh")
		leader.Stdin = strings.NewReader(script)
		process.Group(leader)

		output, err := leader.StdoutPipe()
		check(t, err)
		check(t, leader.Start())

		answer, err := io.ReadAll(output)
		check(t, err)

		child, err := strconv.Atoi(strings.TrimSpace(string(answer)))
		check(t, err)
		waitGone(t, leader.Process.Pid)
		check(t, process.KillGroup(t.Context(), leader.Process.Pid))

		if child != 0 {
			waitGone(t, child)
		}

		_ = leader.Wait()
	}
}

func TestPaused(t *testing.T) {
	t.Parallel()

	child := exec.CommandContext(t.Context(), "/bin/sleep", "60")

	err := child.Start()
	if err != nil {
		t.Fatal(err)
	}

	// The test's context ends first, which kills the process.
	t.Cleanup(func() { _ = child.Wait() })

	if process.Paused(t.Context(), child.Process.Pid) {
		t.Error("a process that runs counts as paused")
	}

	err = child.Process.Signal(syscall.SIGSTOP)
	if err != nil {
		t.Fatal(err)
	}

	for range 100 { // The system may stop it a moment after the signal.
		if process.Paused(t.Context(), child.Process.Pid) {
			return
		}
	}

	t.Error("a process that a signal stopped doesn't count as paused")
}

func TestInterruptEnded(t *testing.T) {
	t.Parallel()

	child := exec.CommandContext(t.Context(), "/bin/sleep", "0")

	err := child.Run()
	if err != nil {
		t.Fatal(err)
	}

	err = process.Interrupt(t.Context(), child.Process)
	if !errors.Is(err, os.ErrProcessDone) {
		t.Errorf("an interrupt of an ended process: %v", err)
	}
}
