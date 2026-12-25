// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afakt_test

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/support/testkit"
)

// The linked program names the version of a server that has none of its routes.
func TestOlderServer(t *testing.T) {
	t.Parallel()

	binary := testkit.Binary(t, os.Getenv("AFAKT_TEST_BINARY"))
	//nolint:gosec // Bazel supplies this path.
	cmd := exec.CommandContext(t.Context(), binary,
		"llm", "profile", "create", "claude-code", "primary")
	cmd.Env = []string{"AFAKT_CONFIG=" + testkit.OldServer(t, "v0.0.1"), "HOME=" + t.TempDir()}

	var stdout, stderr bytes.Buffer

	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()

	const (
		start = "error: version-mismatch: The running afakt server (v0.0.1) "
		end   = " Stop the server, which is process 4711, and start it again: afakt server start\n"
	)

	// With a build label, afakt also knows which one is older.
	if cmd.ProcessState.ExitCode() != 1 || stdout.Len() != 0 ||
		!strings.HasPrefix(stderr.String(), start) || !strings.HasSuffix(stderr.String(), end) {
		t.Errorf("got %v, stdout %q, stderr %q", err, &stdout, &stderr)
	}
}
