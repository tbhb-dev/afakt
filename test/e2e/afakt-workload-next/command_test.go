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

	dir := filepath.Dir(path)

	showVersion := exec.CommandContext(t.Context(), "./afakt-workload-next", "--version")
	showVersion.Dir = dir

	version, err := showVersion.CombinedOutput()
	if err != nil || strings.TrimSpace(string(version)) == "" {
		t.Fatalf("version = %q, %v", version, err)
	}

	wrongFlag := exec.CommandContext(t.Context(), "./afakt-workload-next", "--unexpected")
	wrongFlag.Dir = dir

	failure, err := wrongFlag.CombinedOutput()
	if err == nil || !strings.Contains(string(failure), "unknown flag") {
		t.Fatalf("invalid flag = %q, %v", failure, err)
	}
}
