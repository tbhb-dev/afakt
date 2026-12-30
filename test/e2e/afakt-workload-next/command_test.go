// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworkloadnext_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSupervisorCommand(t *testing.T) {
	t.Parallel()

	path, err := filepath.Abs(os.Getenv("AFAKT_SUPERVISOR_TEST_BINARY"))
	if err != nil {
		t.Fatal(err)
	}

	// #nosec G204 G702 -- Reads the version from Bazel’s supervisor binary.
	version, err := exec.CommandContext(t.Context(), path, "--version").CombinedOutput()
	if err != nil || strings.TrimSpace(string(version)) == "" {
		t.Fatalf("version = %q, %v", version, err)
	}

	// #nosec G204 G702 -- Exercises flag handling in the built supervisor.
	failure, err := exec.CommandContext(t.Context(), path, "--unexpected").CombinedOutput()
	if err == nil || !strings.Contains(string(failure), "unknown flag") {
		t.Fatalf("invalid flag = %q, %v", failure, err)
	}
}
