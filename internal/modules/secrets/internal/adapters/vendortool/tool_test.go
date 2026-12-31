// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vendortool_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/vendortool"
	testkit "go.tbhb.dev/afakt/internal/platform/testutil"
)

const (
	fixtureMode   = 0o700
	privateMarker = "private-fixture-text"
)

func vendor(t *testing.T) vendortool.Vendor {
	t.Helper()

	answer := regexp.MustCompile(`(v?[^ ]+) \(fixture\)`)

	return vendortool.Vendor{
		Name:    "fixture",
		Folders: []string{t.TempDir(), t.TempDir()},
		Answer:  answer,
		Oldest:  "v1.2.3",
		Before:  "v2.0.0",
	}
}

func must(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// unixPaths reports whether this computer's absolute paths start with a slash, as on macOS
// and Linux. On Windows, they start with a drive.
func unixPaths() bool { return filepath.IsAbs("/bin/sh") }

// needsShell skips a test on a computer whose programs can't be shell scripts.
func needsShell(t *testing.T) {
	t.Helper()

	if !unixPaths() {
		t.Skip("the stand-in is a shell script")
	}
}

// script writes a shell script as a program.
func script(t *testing.T, path, body string) {
	t.Helper()

	testkit.WriteProgram(t, path, []byte("#!/bin/sh\n"+body))
}

func requireCode(t *testing.T, err error, code secrets.Code) {
	t.Helper()

	failure, ok := errors.AsType[*secrets.Error](err)
	if !ok || failure.Code != code || strings.Contains(err.Error(), privateMarker) {
		t.Fatalf("want redacted %s, got %v", code, err)
	}
}

// The folders that InstallFolders names have no program that afakt runs on Windows yet.
func TestFindInstallFolders(t *testing.T) {
	t.Parallel()

	spec, person := vendor(t), t.TempDir()
	spec.Name = "afakt-fixture" // No computer has it in a system's folder.
	spec.Folders = vendortool.InstallFolders(person)

	bin := filepath.Join(person, ".local", "bin")
	must(t, os.MkdirAll(bin, fixtureMode))
	script(t, filepath.Join(bin, spec.Name), "echo '1.2.3 (fixture)'")

	_, err := spec.Find(t.Context(), t.TempDir())
	if unixPaths() {
		must(t, err)
	} else {
		requireCode(t, err, secrets.ToolUntested)
	}
}

func TestFind(t *testing.T) {
	t.Parallel()
	needsShell(t)

	spec, home := vendor(t), t.TempDir()

	_, err := spec.Find(t.Context(), home)
	requireCode(t, err, secrets.ToolMissing)

	path := filepath.Join(spec.Folders[0], spec.Name)
	script(t, filepath.Join(spec.Folders[1], spec.Name), "echo 'v1.9.0 (fixture)'")

	for _, body := range []string{
		"echo '1.2.2 (fixture)'",
		"echo '2.0.0 (fixture)'",
		"echo '1.2.3 (fixture) " + privateMarker + "'",
	} {
		script(t, path, body)
		_, err = spec.Find(t.Context(), home)
		requireCode(t, err, secrets.ToolUntested)
	}

	// Who else can write to the program doesn't count, only that it's a file, and its version.
	for body, want := range map[string]secrets.Code{
		"echo '2.0.0 (fixture)'": secrets.ToolUntested,
		"echo '1.2.3 (fixture)'": "",
	} {
		script(t, path, body)
		//nolint:gosec // A program that the group and others can write to.
		must(t, os.Chmod(path, 0o777))

		tool, err := spec.Find(t.Context(), home)
		if want != "" {
			requireCode(t, err, want)
		} else if err != nil || filepath.Base(tool.Path()) != spec.Name {
			t.Fatalf("a program that others can write to: %q, %v", tool.Path(), err)
		}
	}

	must(t, os.Remove(path))
	must(t, os.Mkdir(path, fixtureMode))
	_, err = spec.Find(t.Context(), home)
	requireCode(t, err, secrets.ToolUntested)
}

// The version can come late, from a child of the tool, and then it still counts. Without one, the
// error doesn't blame the version. The silent child holds the output open until afakt ends it.
func TestFindWaits(t *testing.T) {
	t.Parallel()
	needsShell(t)

	const silent = "tool-failed: fixture didn't say its version"

	for body, want := range map[string]string{
		"(sleep 1; echo '1.2.3 (fixture)') &": "",
		"sleep 60 &":                          "tool-failed: the tool didn't answer in time",
		"exit 0":                              silent,
		"exit 1":                              silent,
		"echo '" + privateMarker + "' >&2; exit 1": silent,
	} {
		t.Run(body, func(t *testing.T) {
			t.Parallel()

			spec := vendor(t)
			script(t, filepath.Join(spec.Folders[0], spec.Name), body)

			got := ""

			_, err := spec.Find(t.Context(), t.TempDir())
			if err != nil {
				got = err.Error()
			}

			if got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}

func fixture(t *testing.T) (vendortool.Tool, string) {
	t.Helper()
	needsShell(t)

	spec, home := vendor(t), t.TempDir()
	path := filepath.Join(spec.Folders[0], spec.Name)
	body, err := os.ReadFile("testdata/fixture.sh")
	must(t, err)

	target := filepath.Join(t.TempDir(), spec.Name)
	testkit.WriteProgram(t, target, body)
	must(t, os.Symlink(target, path))
	script(t, filepath.Join(spec.Folders[1], spec.Name), "echo 'v1.9.0 (fixture)'")
	tool, err := spec.Find(t.Context(), home)
	must(t, err)
	must(t, os.Remove(path))

	return tool, home
}

func TestOutput(t *testing.T) {
	t.Setenv("PARENT_PRIVATE", privateMarker)
	tool, home := fixture(t)

	out, status, err := tool.Output(t.Context(), home, []string{"EXTRA=" + home}, "inspect")
	if string(out) != "ok\n" || status != 7 || err != nil {
		t.Fatalf("unexpected output or status: %q, %d, %v", out, status, err)
	}

	_, _, err = tool.Output(t.Context(), home, nil, "overflow")
	requireCode(t, err, secrets.ToolFailed)
	must(t, os.RemoveAll(filepath.Join(home, processFile)))
	must(t, os.Mkdir(filepath.Join(home, processFile), fixtureMode))
	_, _, err = tool.Output(t.Context(), home, nil, waitMode)
	requireCode(t, err, secrets.ToolFailed)
}

// The tool of a child has ended by itself, and the other one waits. The end of the call doesn't
// wait for the output that the child holds open.
func TestOutputEndsChildren(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		mode    string
		cancels bool
	}{{childName, false}, {childName, true}, {waitMode, true}} {
		t.Run(fmt.Sprint(test), func(t *testing.T) {
			t.Parallel()
			tool, home := fixture(t)

			ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
			defer cancel()

			done := make(chan error, 1)

			go func() {
				out, _, err := tool.Output(ctx, home, nil, test.mode)
				if err == nil && string(out) != "ok\n" {
					err = errors.New("the output is " + string(out)) //nolint:err113 // Only here.
				}

				done <- err
			}()

			pid := childPID(ctx, t, home)

			if !test.cancels {
				must(t, <-done)
				waitGone(t, pid)

				return
			}

			began := time.Now()

			cancel()
			requireCode(t, <-done, secrets.Cancelled)

			if took := time.Since(began); took > waitLimit {
				t.Errorf("the end took %s", took)
			}

			waitGone(t, pid)
		})
	}
}

func childPID(ctx context.Context, t *testing.T, home string) int {
	t.Helper()

	ticker := time.NewTicker(pollPause)
	defer ticker.Stop()

	for ctx.Err() == nil {
		//nolint:gosec // This file is written by the test fixture.
		data, err := os.ReadFile(filepath.Join(home, childName))

		pid, parseErr := strconv.Atoi(strings.TrimSpace(string(data)))
		if err == nil && parseErr == nil && pid > 1 {
			return pid
		}

		<-ticker.C
	}

	t.Fatal("child did not start")

	return 0
}
