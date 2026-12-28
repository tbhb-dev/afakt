// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/supervisor"
)

// The launcher is the afakt-workload beside the running program. Without one, nothing
// gets served. A copy of this test in a folder of its own shows both.
func TestLaunch(t *testing.T) {
	const inCopy = "AFAKT_TEST_LAUNCH"

	if os.Getenv(inCopy) != "" {
		err := supervisor.Launch(func(launcher string) error {
			fmt.Println("served", filepath.Base(launcher))

			return os.ErrClosed
		})
		fmt.Println("error", err)

		return
	}

	t.Setenv(inCopy, "1")

	own, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	program, err := os.ReadFile(own) //nolint:gosec // This test's own program.
	if err != nil {
		t.Fatal(err)
	}

	folder := t.TempDir()
	run := func(file, want string) {
		t.Helper()

		path := filepath.Join(folder, file)

		err := os.WriteFile(path, program, 0o700) //nolint:gosec // It has to run.
		if err != nil {
			t.Fatal(err)
		}

		//nolint:gosec // The copy of this test's own program.
		output, err := exec.CommandContext(t.Context(), filepath.Join(folder, "copy"),
			"-test.run=^TestLaunch$").CombinedOutput()
		if err != nil || !strings.HasPrefix(string(output), want) {
			t.Errorf("with %s: %v, output %q, want %q", file, err, output, want)
		}
	}

	run("copy", "error afakt-workload is missing from ")
	run("afakt-workload", "served afakt-workload\nerror serve: file already closed\n")
}
