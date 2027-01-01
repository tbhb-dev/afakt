// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package devtool_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/forge/internal/adapters/devtool"
)

// TestReturnsEvents has a shell in place of Bazel, which then runs the file test.
func TestReturnsEvents(t *testing.T) {
	shell, err := exec.LookPath("sh")
	if err != nil {
		t.Skip(err) // Windows doesn't have this shell.
	}

	t.Chdir(t.TempDir())
	t.Setenv("PATH", t.TempDir())
	t.Setenv("TMPDIR", t.TempDir())

	script := `echo "$2"; echo event > "${1#--build_event_text_file=}"; exit "$3"`

	err = errors.Join(os.Symlink(shell, filepath.Join(os.Getenv("PATH"), "bazelisk")),
		os.WriteFile("test", []byte(script), 0o600))
	if err != nil {
		t.Fatal(err)
	}

	for status, want := range map[string]string{"0": "", "3": "event\n"} {
		var out strings.Builder

		events, err := devtool.Test(t.Context(), &out, "//p:p_test", status)
		if events != want || (err != nil) != (status == "3") || out.String() != "//p:p_test\n" {
			t.Errorf("status %s: events %q, output %q, %v", status, events, out.String(), err)
		}
	}

	left, err := os.ReadDir(os.Getenv("TMPDIR"))
	if err != nil || len(left) > 0 {
		t.Errorf("files left behind: %v, %v", left, err)
	}
}
