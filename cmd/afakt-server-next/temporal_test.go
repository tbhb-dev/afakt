// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/workflow"

	"go.tbhb.dev/afakt/internal/platform/events"
	"go.tbhb.dev/afakt/internal/platform/events/relay"
	"go.tbhb.dev/afakt/internal/platform/history"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/temporalserver"
	"go.tbhb.dev/afakt/internal/platform/temporalworker"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

const (
	eventStream = "AFAKT_EVENTS"
	// Far more than the relay's second, for a busy machine.
	eventLimit = 20 * time.Second
)

func moduleWorkflow(workflow.Context) (string, error) { return "ran", nil }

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

func newProjectChange() history.Change {
	var change history.Change

	change.Kind, change.Revision, change.HappenedAt = history.Project, 1, time.Now()
	change.RecordID = typeid.New(history.Project.IDPrefix(), time.Now(), idbytes.New())
	change.ProjectID, change.Actor.Kind = change.RecordID, history.Operator
	change.Fields = []history.Field{{Name: "name", Value: "probe"}}

	return change
}

// recordChange writes a change with its event, as a module does beside its own rows.
func recordChange(t *testing.T, deps moduleDeps) history.Change {
	t.Helper()

	change := newProjectChange()
	handle := deps.db.For("probe")

	err := handle.InTx(t.Context(), func(ctx context.Context) error {
		return events.RecordChange(ctx, handle, change)
	})
	if err != nil {
		t.Fatalf("record a change: %v", err)
	}

	return change
}

// awaitEvent reads the event of subject from the stream.
func awaitEvent(t *testing.T, deps moduleDeps, subject string) {
	t.Helper()

	streams, err := deps.bus.JetStream()
	if err != nil {
		t.Fatal(err)
	}

	for deadline := time.Now().Add(eventLimit); ; time.Sleep(50 * time.Millisecond) {
		stream, err := streams.Stream(t.Context(), eventStream)
		if err == nil {
			_, err = stream.GetLastMsgForSubject(t.Context(), subject)
		}

		if err == nil {
			return
		}

		if time.Now().After(deadline) {
			t.Fatalf("no event of %s in %s: %v", subject, eventStream, err)
		}
	}
}

func runModuleWorkflow(t *testing.T, deps moduleDeps) {
	t.Helper()

	var (
		options client.StartWorkflowOptions
		result  string
	)

	options.TaskQueue = temporalworker.Queue

	run, err := deps.temporal.ExecuteWorkflow(t.Context(), options, moduleWorkflow)
	if err != nil || run == nil {
		t.Fatal(err)

		return
	}

	err = run.Get(t.Context(), &result)
	if err != nil || result != "ran" {
		t.Fatalf("the module's workflow = %q, %v", result, err)
	}
}

func relayRunID(t *testing.T, temporal client.Client) string {
	t.Helper()

	described, err := temporal.DescribeWorkflowExecution(t.Context(), relay.WorkflowID, "")
	if err != nil {
		t.Fatalf("describe the relay's workflow: %v", err)
	}

	return described.GetWorkflowExecutionInfo().GetExecution().GetRunId()
}

func assertTemporalReady(t *testing.T, healthAddr string) {
	t.Helper()

	status, body := doRequest(t, tcpClient(), http.MethodGet, "http://"+healthAddr+"/readyz")

	var ready map[string]bool

	err := json.Unmarshal([]byte(body), &ready)
	if err != nil || status != http.StatusOK || !ready["temporal"] {
		t.Fatalf("GET /readyz = %d %q, want temporal ready", status, body)
	}
}

// runOnce runs the server on dir while use runs, and returns the run of the relay.
func runOnce(t *testing.T, dir string, use func(moduleDeps, history.Change)) string {
	t.Helper()

	var deps moduleDeps

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	healthAddr, done := startServer(ctx, t, dir, capturedModules(&deps))
	assertTemporalReady(t, healthAddr)

	change := recordChange(t, deps)
	awaitEvent(t, deps, change.Subject())
	runModuleWorkflow(t, deps)
	use(deps, change)

	runID := relayRunID(t, deps.temporal)

	cancel()

	if code := <-done; code != 0 {
		t.Fatalf("server exit = %d", code)
	}

	return runID
}

func TestChangeEventsReachTheStreamAcrossRestart(t *testing.T) {
	// Bazel's own temp folder can exceed Unix socket path limits on macOS.
	t.Setenv("TMPDIR", "/tmp")

	dir := t.TempDir()

	var first history.Change

	firstRun := runOnce(t, dir, func(deps moduleDeps, change history.Change) {
		first = change
		// The default project's event, which the first start records.
		awaitEvent(t, deps, "afakt.events.project_01kc000000e008000000000001.project.*")
	})

	info, err := os.Stat(filepath.Join(dir, temporalDirName))
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("Temporal's folder = %v, %v; want mode 700", info, err)
	}

	secondRun := runOnce(t, dir, func(deps moduleDeps, _ history.Change) {
		awaitEvent(t, deps, first.Subject())
	})
	if secondRun != firstRun {
		t.Errorf("the relay's run = %s after a restart, want %s", secondRun, firstRun)
	}
}

func TestOutsideTemporal(t *testing.T) {
	// Bazel's own temp folder can exceed Unix socket path limits on macOS.
	t.Setenv("TMPDIR", "/tmp")

	outside, err := temporalserver.Start(
		t.Context(), "test", t.TempDir(), slog.New(slog.DiscardHandler),
	)
	if err != nil || outside == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(outside.Stop)

	dir := t.TempDir()

	var deps moduleDeps

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	args := []string{
		"--data-dir=" + dir, testHealthFlag,
		"--temporal-address=" + outside.GetFrontendHostPort(),
		"--temporal-namespace=" + outside.GetDefaultNamespace(),
	}
	_, done := startServerWithLogs(ctx, t, args, capturedModules(&deps))

	awaitEvent(t, deps, recordChange(t, deps).Subject())
	relayRunID(t, outside.Client)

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
			append([]string{testDataDirFlag}, test.args...), io.Discard, io.Discard, "test",
		)

		proc.LookupEnv = func(name string) (string, bool) {
			value, ok := test.env[name]

			return value, ok
		}

		cfg, _, err := load(proc)
		if err != nil || cfg.temporalAddress != test.address ||
			cfg.temporalNamespace != test.namespace {
			t.Errorf("%s: %q, %q, %v", test.name, cfg.temporalAddress, cfg.temporalNamespace, err)
		}
	}
}
