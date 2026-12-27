// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process_test

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"testing"

	"go.tbhb.dev/afakt/internal/driver/linux/process"
)

func TestSignatureCapabilityMatrix(t *testing.T) {
	t.Parallel()

	for _, requirement := range []string{"", "anchor apple"} {
		signed, err := process.System{}.Signed(t.Context(), os.Args[0], requirement)
		if signed || !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("requirement %q gave %t, %v; want unsupported", requirement, signed, err)
		}
	}

	if !(process.System{}).Groups() {
		t.Error("Linux can end a process group")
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

	if (process.System{}).Paused(t.Context(), child.Process.Pid) {
		t.Error("a process that runs counts as paused")
	}

	err = child.Process.Signal(syscall.SIGSTOP)
	if err != nil {
		t.Fatal(err)
	}

	for range 100 { // The system may stop it a moment after the signal.
		if (process.System{}).Paused(t.Context(), child.Process.Pid) {
			return
		}
	}

	t.Error("a process that a signal stopped doesn't count as paused")
}
