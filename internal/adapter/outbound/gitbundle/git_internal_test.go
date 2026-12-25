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
	"strconv"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"
)

// script writes a shell script at path.
func script(t *testing.T, path, body string) {
	t.Helper()

	err := os.MkdirAll(filepath.Dir(path), 0o700)
	if err == nil {
		//nolint:gosec // A program, so it has to be executable.
		err = os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o700)
	}

	if err != nil {
		t.Fatal(err)
	}
}

// read returns a file's text, or nothing if there's no file.
func read(t *testing.T, path string) string {
	t.Helper()

	data, err := os.ReadFile(path) //nolint:gosec // The test's own file.
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}

	return string(data)
}

// fakeGit writes a "git" into folder that records each call in calls, and
// answers every one of them with answer.
func fakeGit(t *testing.T, folder, calls, answer string) {
	t.Helper()
	script(t, filepath.Join(folder, "git"),
		fmt.Sprintf("echo \"$*\" >>'%s'\nprintf '%%s\\n' '%s'", calls, answer))
}

func TestFindRefusesRelativeEntries(t *testing.T) {
	root := t.TempDir()
	calls, good := filepath.Join(root, "calls"), t.TempDir()
	fakeGit(t, root, calls, "git version 2.45.0")
	fakeGit(t, filepath.Join(root, "bin"), calls, "git version 2.45.0")
	fakeGit(t, good, filepath.Join(root, "good-calls"), "git version 2.45.0")
	t.Chdir(root)

	for _, godebug := range []string{"", "execerrdot=0"} {
		t.Setenv("GODEBUG", godebug)

		for _, entry := range []string{".", "", "bin"} {
			t.Setenv("PATH", entry+string(os.PathListSeparator)+good)

			_, err := ReadHead(t.Context(), root)
			if !errors.Is(err, exec.ErrDot) || read(t, calls) != "" {
				t.Errorf(
					"PATH %q, GODEBUG %q: ran %q, error %v",
					entry,
					godebug,
					read(t, calls),
					err,
				)
			}
		}
	}

	t.Setenv("PATH", good)

	found, err := find(t.Context())
	if err != nil || found.path != filepath.Join(good, "git") {
		t.Errorf("an absolute entry: %q, %v", found.path, err)
	}

	t.Setenv("PATH", t.TempDir())

	_, err = find(t.Context())
	if !errors.Is(err, exec.ErrNotFound) {
		t.Errorf("no git: %v", err)
	}
}

func TestFindRefusesOldVersions(t *testing.T) { //nolint:paralleltest // It sets PATH.
	for answer, accepted := range map[string]bool{
		"git version 2.45.0":                  true,
		"git version 2.45.1.windows.1":        true,
		"git version 2.50.1 (Apple Git-155)":  true,
		"git version 3.0.0":                   true,
		"git version 2.44.4":                  false,
		"git version 2.39.5 (Apple Git-154)":  false,
		"git version 1.99.0":                  false,
		"git version 2":                       false,
		"git version two":                     false,
		"something else " + strconv.Itoa(245): false,
		"":                                    false,
	} {
		folder := t.TempDir()
		calls := filepath.Join(folder, "calls")
		fakeGit(t, folder, calls, answer)
		t.Setenv("PATH", folder)

		if accepted {
			_, err := find(t.Context())
			if err != nil {
				t.Errorf("%q: %v", answer, err)
			}

			continue
		}

		// The error names the version that's there and the one that's needed.
		_, err := ReadHead(t.Context(), folder)
		if !errors.Is(err, errVersion) || !strings.Contains(err.Error(), "2.45.0") ||
			!strings.Contains(err.Error(), strings.TrimPrefix(answer, "git version ")) {
			t.Errorf("%q: %v", answer, err)
		}

		if got := read(t, calls); got != "version\n" {
			t.Errorf("%q: Git was called with %q", answer, got)
		}
	}
}

func TestFindComparesAnyVersion(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(run *rapid.T) {
		major := rapid.IntRange(0, 4).Draw(run, "major")
		minor := rapid.IntRange(0, 99).Draw(run, "minor")
		suffix := rapid.SampledFrom([]string{"", ".0", ".1.windows.1", " (Apple Git-155)"}).
			Draw(run, "suffix")

		err := checkVersion(fmt.Sprintf("git version %d.%d%s\n", major, minor, suffix))
		if accepted := major*100+minor >= 245; accepted != (err == nil) {
			run.Fatalf("%d.%d%s: %v", major, minor, suffix, err)
		}
	})
}

// A canceled call returns within seconds, although a child of Git still holds its
// output. It needs a real child process, so it runs in real time.
func TestRunEndsWithChildHoldingOutput(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	pid := filepath.Join(folder, "pid")
	script(t, filepath.Join(folder, "git"), "/bin/sleep 30 &\necho $! >'"+pid+"'\nwait")

	t.Cleanup(func() {
		id, err := strconv.Atoi(strings.TrimSpace(read(t, pid)))
		if err != nil {
			return
		}

		child, err := os.FindProcess(id)
		if err == nil {
			_ = child.Kill()
		}
	})

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()

	start := time.Now()

	_, _, err := git{path: filepath.Join(folder, "git"), env: nil}.run(ctx, folder, "rev-parse")

	took := time.Since(start)
	if !errors.Is(err, context.DeadlineExceeded) || took > 15*time.Second {
		t.Errorf("after %v: %v", took, err)
	}

	if read(t, pid) == "" {
		t.Error("the child never started, so nothing held the output")
	}
}
