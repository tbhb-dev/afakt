// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/workflow"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
	"go.tbhb.dev/afakt/internal/platform/temporalserver"
)

const (
	moduleSignal = "go"
	// A workflow's ID stays the same in each run of the server.
	moduleWorkflowID = "module-workflow"
)

// moduleWorkflow ends once it gets [moduleSignal], so that a restart can come in between.
func moduleWorkflow(ctx workflow.Context) (string, error) {
	workflow.GetSignalChannel(ctx, moduleSignal).Receive(ctx, nil)

	return "ran", nil
}

// capturedModules are the server's own modules, with one more that registers a workflow
// as a module does, and that keeps what modules get.
func capturedModules(captured *moduleDeps) moduleSet {
	mods := defaultModules()
	mods.register = func(deps moduleDeps) (moduleHooks, error) {
		*captured = deps
		deps.registry.RegisterWorkflow(moduleWorkflow)

		return registerModules(deps)
	}

	return mods
}

// dataFolder returns a new data folder that the server accepts. Windows takes its sockets
// only in a folder that has the access list that afakt sets.
func dataFolder(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()

	err := files.MakePrivate(dir)
	if err != nil {
		t.Fatal(err)
	}

	return dir
}

// temporalFolder returns a new data folder for a test that runs the built-in Temporal in
// it. Temporal keeps its database open until the process ends, and Windows can't remove an
// open file. So the removal may fail there, which t.TempDir would report as a failure.
func temporalFolder(t *testing.T) string {
	t.Helper()

	dir := filepath.Join(os.TempDir(), "server-"+rand.Text())

	err := files.MakePrivate(dir)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	return dir
}

// startModuleWorkflow starts the module's workflow on the server's queue, and returns its
// run.
func startModuleWorkflow(t *testing.T, temporal client.Client) string {
	t.Helper()

	var options client.StartWorkflowOptions

	options.ID, options.TaskQueue = moduleWorkflowID, serverQueue

	run, err := temporal.ExecuteWorkflow(t.Context(), options, moduleWorkflow)
	if err != nil || run == nil {
		t.Fatal(err)

		return ""
	}

	return run.GetRunID()
}

func finishModuleWorkflow(t *testing.T, temporal client.Client, runID string) {
	t.Helper()

	err := temporal.SignalWorkflow(t.Context(), moduleWorkflowID, runID, moduleSignal, nil)
	if err != nil {
		t.Fatalf("signal the module's workflow: %v", err)
	}

	var result string

	err = temporal.GetWorkflow(t.Context(), moduleWorkflowID, runID).Get(t.Context(), &result)
	if err != nil || result != "ran" {
		t.Fatalf("the module's workflow = %q, %v", result, err)
	}
}

// runOnce runs the server on dir while use runs.
func runOnce(t *testing.T, dir string, use func(client.Client)) {
	t.Helper()

	var deps moduleDeps

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	args := []string{"--data-dir=" + dir, testHealthFlag}
	logs, done := startServerWithLogs(ctx, t, args, capturedModules(&deps))

	_, err := deps.temporal.CheckHealth(t.Context(), nil)
	if err != nil {
		t.Fatalf("temporal health: %v", err)
	}

	use(deps.temporal)

	cancel()

	if code := <-done; code != 0 {
		t.Fatalf("server exit = %d", code)
	}

	if got := logs(); !strings.Contains(got, `"namespace":"afakt-next"`) ||
		!strings.Contains(got, `"task_queue":"afakt-server-next"`) {
		t.Errorf("worker log missing -next namespace or task queue:\n%s", got)
	}
}

// Temporal's history is in a file, so a workflow that waits goes on after a restart, on the
// server's new worker.
func TestTemporalHistorySurvivesRestart(t *testing.T) {
	// Bazel's own temp folder can exceed Unix socket path limits on macOS.
	t.Setenv("TMPDIR", "/tmp")

	dir := t.TempDir()

	var runID string

	runOnce(t, dir, func(temporal client.Client) {
		runID = startModuleWorkflow(t, temporal)
	})

	info, err := os.Stat(filepath.Join(dir, temporalDirName))
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("Temporal's folder = %v, %v; want mode 700", info, err)
	}

	runOnce(t, dir, func(temporal client.Client) {
		finishModuleWorkflow(t, temporal, runID)
	})
}

func TestOutsideTemporal(t *testing.T) {
	// Bazel's own temp folder can exceed Unix socket path limits on macOS.
	t.Setenv("TMPDIR", "/tmp")

	outside, err := temporalserver.Start(
		t.Context(), "test", temporalFolder(t), slog.New(slog.DiscardHandler),
	)
	if err != nil || outside == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() {
		err := outside.Stop()
		if err != nil {
			t.Error(err)
		}
	})

	dir := dataFolder(t)

	var deps moduleDeps

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	args := []string{
		"--data-dir=" + dir, testHealthFlag,
		"--temporal-address=" + outside.GetFrontendHostPort(),
		"--temporal-namespace=" + outside.GetDefaultNamespace(),
	}
	_, done := startServerWithLogs(ctx, t, args, capturedModules(&deps))

	finishModuleWorkflow(t, outside.Client, startModuleWorkflow(t, deps.temporal))

	cancel()

	if code := <-done; code != 0 {
		t.Fatalf("server exit = %d", code)
	}

	_, err = os.Stat(filepath.Join(dir, temporalDirName))
	if !os.IsNotExist(err) {
		t.Errorf("stat of Temporal's folder = %v, want none beside an outside Temporal", err)
	}
}

func TestNoStartWithoutTheOutsideTemporal(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	var stderr bytes.Buffer

	// Nothing listens on the port 1 of the loopback address.
	args := []string{"--data-dir=" + t.TempDir(), testHealthFlag, "--temporal-address=127.0.0.1:1"}

	status := run(t.Context(), newTestProcess(args, io.Discard, &stderr, "test"), defaultModules())
	if status == 0 || !strings.Contains(stderr.String(), "dial Temporal") {
		t.Fatalf("status = %d, stderr = %q, want a failed dial", status, stderr.String())
	}
}

func TestTemporalSettings(t *testing.T) {
	t.Parallel()

	env := map[string]string{
		temporalAddressEnv: "env:7233", temporalNamespaceEnv: "from-env",
	}

	for _, test := range []struct {
		name               string
		args               []string
		env                map[string]string
		address, namespace string
	}{
		{"neither", nil, nil, "", ""},
		{"the environment", nil, env, "env:7233", "from-env"},
		{
			"a flag first",
			[]string{"--temporal-address=flag:7233", "--temporal-namespace=from-flag"},
			env, "flag:7233", "from-flag",
		},
	} {
		proc := newTestProcess(
			append([]string{testDataDirFlag()}, test.args...), io.Discard, io.Discard, "test",
		)

		proc.LookupEnv = envLookup(test.env)

		cfg, _, err := load(proc)
		if err != nil || cfg.temporalAddress != test.address ||
			cfg.temporalNamespace != test.namespace {
			t.Errorf("%s: %q, %q, %v", test.name, cfg.temporalAddress, cfg.temporalNamespace, err)
		}
	}
}
