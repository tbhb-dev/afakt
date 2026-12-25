// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package gitbundle

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"
)

const version245 = "git version 2.45.0"

// write writes a file, which a script can run.
func write(t interface{ Fatal(args ...any) }, path, text string) {
	//nolint:gosec // Scripts have to be executable.
	err := os.WriteFile(path, []byte(text), 0o700)
	if err != nil {
		t.Fatal(err)
	}
}

// read returns a file's text, or nothing if it can't.
func read(path string) string {
	data, _ := os.ReadFile(path) //nolint:gosec // The test's own file.

	return string(data)
}

func TestFindRefusesRelativeEntries(t *testing.T) {
	root, good := t.TempDir(), t.TempDir()
	calls := filepath.Join(root, "calls")
	record := "#!/bin/sh\necho \"$*\" >>'" + calls + "'\necho " + version245

	t.Chdir(root)

	err := os.Mkdir("bin", 0o700)
	if err != nil {
		t.Fatal(err)
	}

	write(t, "git", record)
	write(t, "bin/git", record)
	write(t, filepath.Join(good, "git"), "#!/bin/sh\necho "+version245)

	// With execerrdot=0, LookPath accepts a relative path, and find still doesn't.
	for _, godebug := range []string{"", "execerrdot=0"} {
		for _, entry := range []string{".", "", "bin"} {
			t.Setenv("GODEBUG", godebug)
			t.Setenv("PATH", entry+":"+good)

			_, err := ReadHead(t.Context(), root)
			if !errors.Is(err, exec.ErrDot) || read(calls) != "" {
				t.Errorf("%q %q: ran %q, error %v", entry, godebug, read(calls), err)
			}
		}
	}

	t.Setenv("PATH", good)

	_, err = find(t.Context())
	if err != nil {
		t.Errorf("an absolute entry: %v", err)
	}
}

func TestFindRefusesOldVersions(t *testing.T) {
	folder := t.TempDir()
	calls, answer := filepath.Join(folder, "calls"), filepath.Join(folder, "answer")
	write(
		t,
		filepath.Join(folder, "git"),
		"#!/bin/sh\necho \"$*\" >>'"+calls+"'\n/bin/cat '"+answer+"'",
	)
	t.Setenv("PATH", folder)

	after := []string{"", ".5", ".1.windows.1", ".1 (Apple Git-155)"}

	rapid.Check(t, func(run *rapid.T) {
		major := rapid.IntRange(0, 4).Draw(run, "major")
		minor := rapid.IntRange(0, 99).Draw(run, "minor")
		before := rapid.SampledFrom([]string{"git version ", "git version x", ""}).
			Draw(run, "before")
		text := fmt.Sprintf(
			"%s%d.%d%s",
			before,
			major,
			minor,
			rapid.SampledFrom(after).Draw(run, "after"),
		)
		accepted := before == "git version " && major*100+minor >= 245

		write(run, answer, text)
		write(run, calls, "")

		// An accepted Git fails too, because it answers rev-parse with its version.
		_, err := ReadHead(t.Context(), folder)

		refused := errors.Is(err, errVersion)
		if refused == accepted || refused != (read(calls) == "version\n") {
			run.Fatalf("%q: called %q, error %v", text, read(calls), err)
		}

		// The error names the version that's there and the one that's needed.
		if refused &&
			(!strings.Contains(err.Error(), text) || !strings.Contains(err.Error(), "2.45.0")) {
			run.Fatalf("%q: error %v", text, err)
		}
	})
}

// A canceled call returns although a child of Git still holds its output. It
// needs a real child process, so it runs in real time.
func TestRunEndsWithChildHoldingOutput(t *testing.T) {
	t.Parallel()

	fake := filepath.Join(t.TempDir(), "git")
	write(t, fake, "#!/bin/sh\n/bin/sleep 20 &\nwait")

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()

	start := time.Now()
	_, _, err := git{path: fake, env: nil}.run(ctx, "/", "rev-parse")
	took := time.Since(start)

	// It took longer than the deadline, so the child did hold the output.
	if !errors.Is(err, context.DeadlineExceeded) || took < 2*time.Second+pipeDelay ||
		took > 15*time.Second {
		t.Errorf("after %v: %v", took, err)
	}
}
