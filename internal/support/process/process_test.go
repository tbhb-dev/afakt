// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process_test

import (
	"os"
	"os/exec"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/support/process"
)

// TestMain is also the child: it waits until something ends it.
func TestMain(m *testing.M) {
	if os.Getenv("AFAKT_TEST_CHILD") == "1" {
		// An empty select would end at once: Go calls it a deadlock.
		time.Sleep(time.Hour)
	}

	os.Exit(m.Run())
}

func TestIdentityAndTerminate(t *testing.T) {
	t.Parallel()

	//nolint:gosec // This test's own program.
	child := exec.CommandContext(t.Context(), os.Args[0])
	child.Env = []string{"AFAKT_TEST_CHILD=1"}
	process.Detach(child)

	err := child.Start()
	if err != nil {
		t.Fatal(err)
	}

	first, err := process.Identity(child.Process.Pid)
	if err != nil {
		t.Fatal(err)
	}

	again, err := process.Identity(child.Process.Pid)
	if err != nil || again != first {
		t.Errorf("a second look gave %q, %v; want %q", again, err, first)
	}

	other, err := process.Identity(os.Getpid())
	if err != nil || other == first {
		t.Errorf("this process has the child's identity %q: %v", other, err)
	}

	err = process.Terminate(child.Process)
	if err != nil {
		t.Fatal(err)
	}

	_ = child.Wait()

	after, err := process.Identity(child.Process.Pid)
	if err == nil && after == first {
		t.Error("an ended process still has its identity")
	}
}
