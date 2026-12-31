// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// A command that can't be put in its job never runs, and nothing of it is left.
func TestStartWithoutJob(t *testing.T) {
	t.Parallel()

	var output strings.Builder

	// The test's own program as a child that would start another and print its ID.
	child := exec.CommandContext(t.Context(), os.Args[0])
	child.Env = []string{"AFAKT_TEST_CHILD=leaver"}
	child.Stdout = &output
	Group(child)

	err := startIn(0, child) // No job has this handle.
	if err == nil || child.ProcessState == nil || output.Len() != 0 {
		t.Errorf("got %v, state %v, output %q", err, child.ProcessState, output.String())
	}
}
