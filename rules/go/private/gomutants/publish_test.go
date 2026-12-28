// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
)

// callsEnv names the file where a fake records that it was started. It is
// outside the scratch directory, which the runner removes.
const callsEnv = "FAKE_CALLS"

// recordCall adds a line for this run of the fake. Without a test that asks,
// there is no file to write. A runner starts one command at a time.
func recordCall(args []string) {
	name := os.Getenv(callsEnv)
	calls, _ := os.ReadFile(name) //nolint:gosec // The test names the file.
	//nolint:gosec // The test names the file.
	_ = os.WriteFile(name, append(calls, strings.Join(args, " ")+"\n"...), 0o600)
}

// late reports cancellation only through Err. The embedded context's Done
// channel stays open while the commands run.
type late struct{ context.Context } //nolint:containedctx // It is a context.

func (late) Err() error { return context.Canceled }

//nolint:paralleltest // requireStopped changes the environment.
func TestRunMainStopped(t *testing.T) {
	const (
		changed = `{"version":1,"files":{"p/p.go":[[7,7]]}}`
		nothing = `{"version":1,"files":{}}`
	)

	for _, test := range []struct {
		name, changes string
		afterward     bool
		calls         int
	}{
		{"diff, command stopped", changed, false, 0},
		{"full, command stopped", "", false, 0},
		{"diff, stopped afterward", changed, true, 2},
		{"full, stopped afterward", "", true, 1},
		{"nothing to mutate, stopped afterward", nothing, true, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			if test.afterward {
				ctx = late{ctx}
			} else {
				cancel()
			}

			requireStopped(ctx, t, test.changes, test.calls)
		})
	}
}

// The runner reports a stop by the error's text, which a changed verb keeps. A caller that asks
// errors.Is sees the difference.
func TestPublishWrapsTheStop(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	var (
		config runConfig
		found  result
	)

	err := publish(ctx, config, found, nil)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("the error doesn't wrap the stop: %v", err)
	}
}

// temporary makes a new directory the system's temporary one, and returns the
// check that nothing is left in it.
func temporary(t *testing.T) func() {
	t.Helper()

	dir := t.TempDir()
	for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(key, dir)
	}

	return func() {
		t.Helper()

		left, err := os.ReadDir(dir)
		if err != nil || len(left) != 0 {
			t.Errorf("the scratch directory is left: %v, %v", left, err)
		}
	}
}

// requireStopped runs the tool under ctx, which has ended, over changes, a
// full run when empty, and requires it to run calls commands and write
// nothing.
func requireStopped(ctx context.Context, t *testing.T, changes string, calls int) {
	t.Helper()

	config := runnerConfig(t)
	// Without a stop, each of these runs exits 0 or writes a report.
	t.Setenv("FAKE_GOMUTANTS_DRY",
		"Discovering mutants... 1 found\n[PENDING] p.go:7:15 >= -> > (CONDITIONALS_BOUNDARY)\n")
	t.Setenv("FAKE_GOMUTANTS_JSON", oneLived)

	args := runnerArgs(config)
	if changes != "" {
		args = append(args, "-changes", write(t, t.TempDir(), "changes", changes))
	}

	record := write(t, t.TempDir(), "calls", "")
	t.Setenv(callsEnv, record)

	requireEmpty := temporary(t)

	code, diagnostic := captureStderr(t, func() int { return runMain(ctx, args) })

	want := "gomutants: stopped before the report: context canceled\n"
	if code != 1 || diagnostic != want {
		t.Errorf("exit %d, stderr %q", code, diagnostic)
	}

	for _, name := range []string{config.log, config.report} {
		_, err := os.Stat(name)
		if !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s was written: %v", name, err)
		}
	}

	data, err := os.ReadFile(record) //nolint:gosec // The test made the file.
	if err != nil || strings.Count(string(data), "\n") != calls {
		t.Errorf("commands run: %q, %v; want %d", data, err, calls)
	}

	requireEmpty()
}
