// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package list_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/worker/list"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// standIn is a server with these workers. Any method that isn't here panics.
type standIn struct {
	factory.Server

	workers []factory.Worker
	err     error
}

func serving(workers ...factory.Worker) standIn { return standIn{nil, workers, nil} }

func failing(err error) standIn { return standIn{nil, nil, err} }

func (s standIn) Workers(context.Context) ([]factory.Worker, error) { return s.workers, s.err }

// answer is what a server says about workers.
func answer(t *testing.T, text string) []factory.Worker {
	t.Helper()

	var workers []factory.Worker

	err := json.Unmarshal([]byte(text), &workers)
	if err != nil {
		t.Fatal(err)
	}

	return workers
}

func fixedNow() time.Time {
	return time.Date(2027, 1, 1, 12, 0, 12, 0, time.UTC)
}

// execute runs the command, and returns its status, standard output and standard error.
func execute(t *testing.T, server factory.Server, args ...string) (int, string, string) {
	t.Helper()

	var stdout, stderr strings.Builder

	var deps factory.Factory

	deps.Server = server
	deps.LookupEnv = func(string) (string, bool) { return "", false }
	cmd := list.NewCmdList(deps, fixedNow, list.Run)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetFlagErrorFunc(cmdutil.FlagErrorFunc)
	cmd.SetArgs(append([]string{}, args...))
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)

	var mode cmdutil.OutputMode // Plain text.

	status := cmdutil.Exit(cmd.ExecuteContext(t.Context()), &stderr, mode)

	return status, stdout.String(), stderr.String()
}

func two(t *testing.T) []factory.Worker {
	t.Helper()

	recent := fixedNow().Add(-12 * time.Second).Format(time.RFC3339)

	return answer(t, `[{"id":"worker_1","name":"linux","labels":{"os":"linux",
		"architecture":"amd64","hypervisor":"cloud-hypervisor","network":"home"},
		"spec":{"unschedulable":true},"status":{"reportedAt":"`+recent+`",
		"conditions":[{"type":"Ready","status":"false","reason":"TakesNoLaunchesYet"}]}},
		{"id":"worker_2","name":"studio","labels":{"os":"macos","architecture":"arm64"},
		"spec":{"unschedulable":false},"status":{"reportedAt":"broken",
		"conditions":[{"type":"Ready","status":"true"}]}}]`)
}

func TestTable(t *testing.T) {
	t.Parallel()

	status, stdout, stderr := execute(t, serving(two(t)...))

	var lines [][]string
	for line := range strings.Lines(stdout) {
		lines = append(lines, strings.Fields(line))
	}

	want := [][]string{
		{"NAME", "READY", "SCHEDULING", "OS", "ARCH", "LABELS", "LAST", "REPORT"},
		{
			"linux", "false", "(TakesNoLaunchesYet)", "cordoned", "linux", "amd64",
			"hypervisor=cloud-hypervisor,network=home", "12s",
		},
		{"studio", "true", "-", "macos", "arm64", "-", "broken"},
	}

	if status != 0 || stderr != "" || !slices.EqualFunc(lines, want, slices.Equal) {
		t.Errorf("%d %q %q", status, stdout, stderr)
	}
}

func TestJSON(t *testing.T) {
	t.Parallel()

	status, stdout, stderr := execute(t, serving(two(t)...), "--json", "--limit=1")

	var got map[string]json.RawMessage

	var workers []factory.Worker

	err := errors.Join(json.Unmarshal([]byte(stdout), &got))
	if err == nil {
		err = json.Unmarshal(got["workers"], &workers)
	}

	if err != nil || status != 0 || string(got["schema_version"]) != `"v1"` || len(workers) != 1 ||
		workers[0].Id != "worker_1" ||
		stderr != "Showing 1 of 2 workers. Use --limit 2 to show all.\n" {
		t.Errorf("%d %q %q %v", status, stdout, stderr, err)
	}
}

func TestNone(t *testing.T) {
	t.Parallel()

	status, stdout, stderr := execute(t, serving())
	if status != 0 || stdout != "" || stderr != "No workers.\n" {
		t.Errorf("none: %d %q %q", status, stdout, stderr)
	}

	_, stdout, _ = execute(t, serving(), "--json")
	if stdout != `{"schema_version":"v1","workers":[]}`+"\n" {
		t.Errorf("none as JSON: %q", stdout)
	}
}

func TestFailures(t *testing.T) {
	t.Parallel()

	down := failing(cmdutil.NewCodeError("server-unreachable", "No server."))
	if status, _, stderr := execute(t, down); status != 1 ||
		stderr != "error: server-unreachable: No server.\n" {
		t.Errorf("without a server: %d %q", status, stderr)
	}

	for _, args := range []string{"--limit=0", "--format=xml", "extra"} {
		status, _, stderr := execute(t, failing(errors.ErrUnsupported), args)
		if status != 1 || !strings.Contains(stderr, "usage") {
			t.Errorf("%s: %d %q", args, status, stderr)
		}
	}
}

// Safety: no control character in a name, a label or a reason reaches the terminal, in
// any format.
func TestNoControlCharacters(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		hostile := rapid.StringOf(rapid.SampledFrom([]rune{
			'a', ' ', '\x1b', '\r', '\n', '\t', '\x00', 0x7f, 0x85, 0x9b, 0x202e,
		}))

		var worker factory.Worker

		worker.Name = hostile.Draw(run, "name")
		reason := hostile.Draw(run, "reason")
		worker.Status.ReportedAt = hostile.Draw(run, "time")
		worker.Labels = map[string]string{
			"os": hostile.Draw(run, "os"), "architecture": hostile.Draw(run, "architecture"),
			hostile.Draw(run, "key"): hostile.Draw(run, "value"),
		}
		worker.Status.Conditions = append(worker.Status.Conditions, factory.WorkerCondition{
			Type: "Ready", Status: "false", Reason: &reason,
		})

		format := rapid.SampledFrom([]string{"--plain", "--json", "--format=human"}).
			Draw(run, "format")

		status, stdout, _ := execute(t, serving(worker), format)

		rows := 2
		if format == "--json" {
			rows = 1
		}

		unsafe := strings.IndexFunc(stdout, func(char rune) bool {
			return char != '\n' && !unicode.IsPrint(char)
		})
		if status != 0 || unsafe >= 0 || strings.Count(stdout, "\n") != rows {
			run.Fatalf("%d %q", status, stdout)
		}
	})
}
