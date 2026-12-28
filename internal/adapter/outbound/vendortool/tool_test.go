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
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vendortool"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/driver/process"
)

const (
	fixtureMode   = 0o700
	privateMarker = "private-fixture-text"
)

func vendor(t *testing.T) vendortool.Vendor {
	t.Helper()

	answer := regexp.MustCompile(`(v?[^ ]+) \(fixture\)`)

	return vendortool.Vendor{
		Name:        "fixture",
		Folders:     []string{t.TempDir(), t.TempDir()},
		Answer:      answer,
		Oldest:      "v1.2.3",
		Before:      "v2.0.0",
		Requirement: "",
	}
}

func must(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// script writes a program. Linux can't start one that another process has open for writing, and
// a child that a parallel test starts would have it open for a moment.
func script(t *testing.T, path, body string) {
	t.Helper()

	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()

	//nolint:gosec // This file is the test executable.
	must(t, os.WriteFile(path, []byte("#!/bin/sh\n"+body), fixtureMode))
}

func requireCode(t *testing.T, err error, code secret.Code) {
	t.Helper()

	failure, ok := errors.AsType[*secret.Error](err)
	if !ok || failure.Code != code || strings.Contains(err.Error(), privateMarker) {
		t.Fatalf("want redacted %s, got %v", code, err)
	}
}

func TestFind(t *testing.T) {
	t.Parallel()

	spec, home := vendor(t), t.TempDir()

	_, err := spec.Find(t.Context(), home)
	if !process.Groups() {
		requireCode(t, err, secret.ToolUntested)

		return
	}

	requireCode(t, err, secret.ToolMissing)

	path := filepath.Join(spec.Folders[0], spec.Name)
	script(t, filepath.Join(spec.Folders[1], spec.Name), "echo 'v1.9.0 (fixture)'")

	for _, body := range []string{
		"echo '1.2.2 (fixture)'",
		"echo '2.0.0 (fixture)'",
		"echo '1.2.3 (fixture) " + privateMarker + "'",
	} {
		script(t, path, body)
		_, err = spec.Find(t.Context(), home)
		requireCode(t, err, secret.ToolUntested)
	}

	script(t, path, `touch "$HOME/ran"; echo '1.2.3 (fixture)'`)

	const requirement = `anchor apple generic and identifier "fixture.invalid"`

	_, unsupported := process.Signed(t.Context(), path, requirement)
	if unsupported == nil {
		spec.Requirement = requirement
		_, err = spec.Find(t.Context(), home)
		requireCode(t, err, secret.ToolUntested)

		spec.Requirement = ""
	}

	//nolint:gosec // Exercise rejection of writable executables.
	must(t, os.Chmod(path, 0o722))
	_, err = spec.Find(t.Context(), home)
	requireCode(t, err, secret.ToolUntested)

	_, err = os.Stat(filepath.Join(home, "ran"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unverified tool ran: %v", err)
	}

	// A system without signatures relies on the other checks.
	if errors.Is(unsupported, errors.ErrUnsupported) {
		must(t, os.Remove(path))
		script(t, path, `echo '1.2.3 (fixture)'`)

		spec.Requirement = requirement
		_, err = spec.Find(t.Context(), home)
		must(t, err)
	}
}

// The version can come late, from a child of the tool, and then it still counts. Without one, the
// error doesn't blame the version. The silent child holds the output open until afakt ends it.
func TestFindWaits(t *testing.T) {
	t.Parallel()

	if !process.Groups() {
		t.Skip("process groups unavailable")
	}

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

	if !process.Groups() {
		t.Skip("process groups unavailable")
	}

	spec, home := vendor(t), t.TempDir()
	path := filepath.Join(spec.Folders[0], spec.Name)
	body, err := os.ReadFile("testdata/fixture.sh")
	must(t, err)

	// The checkout's own file can be writable by its group, and afakt refuses such a program.
	target := filepath.Join(t.TempDir(), spec.Name)
	script(t, target, string(body))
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
	requireCode(t, err, secret.ToolFailed)
	must(t, os.RemoveAll(filepath.Join(home, processFile)))
	must(t, os.Mkdir(filepath.Join(home, processFile), fixtureMode))
	_, _, err = tool.Output(t.Context(), home, nil, "wait")
	requireCode(t, err, secret.ToolFailed)
}

// The tool of a child has ended by itself, and the other one waits. The end of the call doesn't
// wait for the output that the child holds open.
func TestOutputEndsChildren(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		mode    string
		cancels bool
	}{{"child", false}, {"child", true}, {"wait", true}} {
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
			requireCode(t, <-done, secret.Cancelled)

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
		data, err := os.ReadFile(filepath.Join(home, "child"))

		pid, parseErr := strconv.Atoi(strings.TrimSpace(string(data)))
		if err == nil && parseErr == nil && pid > 1 {
			return pid
		}

		<-ticker.C
	}

	t.Fatal("child did not start")

	return 0
}
