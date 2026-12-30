// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package process_test

import (
	"os/exec"
	"syscall"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
)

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
