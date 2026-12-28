// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afakt_test

import (
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/cmd/afakt/afakt"
	"go.tbhb.dev/afakt/internal/support/testkit"
)

func TestVersion(t *testing.T) {
	t.Setenv("AFAKT_SERVER_PORT", "invalid")
	t.Setenv("AFAKT_CONFIG", t.TempDir())

	for _, arg := range []string{"--version", "version"} {
		var stdout, stderr strings.Builder

		build := afakt.BuildInfo{Version: "v1.2.3"}

		code := afakt.Main(t.Context(), build, []string{arg}, &stdout, &stderr)
		if code != 0 || stdout.String() != "v1.2.3\n" || stderr.Len() != 0 {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", arg, code, &stdout, &stderr)
		}
	}
}

// No service program is beside this test. With one, the test would become the service.
func TestWorkerHandoff(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"server", "worker"} {
		var stdout, stderr strings.Builder

		build := afakt.BuildInfo{Version: "dev"}

		code := afakt.Main(t.Context(), build, []string{name, "start"}, &stdout, &stderr)
		if code != 1 || stdout.Len() != 0 ||
			!strings.HasPrefix(stderr.String(), "error: failure: afakt-"+name+" is missing from ") {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", name, code, &stdout, &stderr)
		}
	}
}

// Main gives its version to the client, which compares it with the server's after an
// answer that it can't read.
func TestOlderServer(t *testing.T) {
	t.Setenv("AFAKT_CONFIG", testkit.OldServer(t, "v0.1.0-dev.9+abc"))

	var stdout, stderr strings.Builder

	build := afakt.BuildInfo{Version: "v0.1.0-dev.10+def"}
	args := []string{"llm", "profile", "create", "claude-code", "primary"}
	code := afakt.Main(t.Context(), build, args, &stdout, &stderr)

	const want = "error: version-mismatch: The running afakt server (v0.1.0-dev.9+abc) is older " +
		"than this afakt (v0.1.0-dev.10+def). Stop the server, which is process 4711, and start " +
		"it again: afakt server start\n"
	if code != 1 || stdout.Len() != 0 || stderr.String() != want {
		t.Errorf("exit %d, stdout %q, stderr %q, want %q", code, &stdout, &stderr, want)
	}
}
