// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process_test

import (
	"context"
	"errors"
	"os/exec"
	"syscall"
	"testing"

	"go.tbhb.dev/afakt/internal/driver/macos/process"
)

func TestSignatureCapabilityMatrix(t *testing.T) {
	t.Parallel()

	canceled, cancel := context.WithCancel(t.Context())
	cancel()

	const apple, byApple = "/bin/ls", "anchor apple"

	for _, test := range []struct {
		name, path, requirement string
		canceled, signed, fails bool
	}{
		{"Apple's program", apple, byApple, false, true, false},
		{"another signer", apple, `identifier "fixture.invalid"`, false, false, false},
		{"no file", "/fixture.invalid", byApple, false, false, false},
		{"no requirement, so no child", "/fixture.invalid", "", true, true, false},
		{"no time to check", apple, byApple, true, false, true},
	} {
		ctx := t.Context()
		if test.canceled {
			ctx = canceled
		}

		signed, err := process.System{}.Signed(ctx, test.path, test.requirement)
		if signed != test.signed || (err != nil) != test.fails {
			t.Errorf("%s: got %t, %v", test.name, signed, err)
		}

		// A caller may accept a file on a system that checks none.
		if errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("%s: macOS checks signatures, but says %v", test.name, err)
		}
	}

	if !(process.System{}).Groups() {
		t.Error("macOS can end a process group")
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
