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

	"github.com/spf13/cobra"
	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/worker/list"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/sdk/go/workers"
)

// standIn is a server with these workers.
type standIn struct {
	workers []workers.Worker
	err     error
}

func serving(found ...workers.Worker) standIn { return standIn{found, nil} }

func failing(err error) standIn { return standIn{nil, err} }

func (s standIn) Workers(context.Context) ([]workers.Worker, error) { return s.workers, s.err }

// answer is what a server says about workers.
func answer(t *testing.T, text string) []workers.Worker {
	t.Helper()

	var found []workers.Worker

	err := json.Unmarshal([]byte(text), &found)
	if err != nil {
		t.Fatal(err)
	}

	return found
}

func fixedNow() time.Time {
	return time.Date(2027, 1, 1, 12, 0, 12, 0, time.UTC)
}

// execute runs the command below a root with the output flags, and returns its status,
// standard output and standard error.
func execute(t *testing.T, server list.Server, args ...string) (int, string, string) {
	t.Helper()

	var stdout, stderr strings.Builder

	root := new(cobra.Command)
	root.Use = "afakt"
	root.SilenceErrors, root.SilenceUsage = true, true
	root.SetFlagErrorFunc(cli.FlagErrorFunc)

	var process cli.Process

	process.LookupEnv = func(string) (string, bool) { return "", false }

	root.AddCommand(list.NewCmdList(list.Options{
		Connect: func() (list.Server, error) { return server, nil },
		Process: process, Output: cli.RegisterOutputFlags(root, "AFAKT_NEXT_"), Now: fixedNow,
	}, list.Run))
	root.SetArgs(append([]string{"list"}, args...))
	root.SetOut(&stdout)
	root.SetErr(&stderr)

	var mode cli.OutputMode // Plain text.

	status := cli.Exit(root.ExecuteContext(t.Context()), &stderr, mode)

	return status, stdout.String(), stderr.String()
}

func two(t *testing.T) []workers.Worker {
	t.Helper()

	recent := fixedNow().Add(-12 * time.Second).Format(time.RFC3339)

	return answer(t, `[{"id":"worker_1","name":"linux","labels":{"os":"linux",
		"architecture":"amd64","hypervisor":"cloud-hypervisor","network":"home"},
		"spec":{"unschedulable":true},"status":{"reportedAt":"`+recent+`",
		"conditions":[{"type":"Ready","status":"False","reason":"TakesNoLaunchesYet"}]}},
		{"id":"worker_2","name":"studio","labels":{"os":"macos","architecture":"arm64"},
		"spec":{"unschedulable":false},"status":{"reportedAt":"broken",
		"conditions":[{"type":"Ready","status":"True"}]}}]`)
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

	var shown []workers.Worker

	err := errors.Join(json.Unmarshal([]byte(stdout), &got))
	if err == nil {
		err = json.Unmarshal(got["workers"], &shown)
	}

	if err != nil || status != 0 || string(got["schema_version"]) != `"v1"` || len(shown) != 1 ||
		shown[0].Id != "worker_1" ||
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

	down := failing(cli.NewCodeError("server-unreachable", "No server."))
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

		var worker workers.Worker

		worker.Name = hostile.Draw(run, "name")
		reason := hostile.Draw(run, "reason")
		worker.Status.ReportedAt = hostile.Draw(run, "time")
		worker.Labels = map[string]string{
			"os": hostile.Draw(run, "os"), "architecture": hostile.Draw(run, "architecture"),
			hostile.Draw(run, "key"): hostile.Draw(run, "value"),
		}
		worker.Status.Conditions = append(worker.Status.Conditions, workers.WorkerCondition{
			Type: "Ready", Status: "False", Reason: &reason,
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
