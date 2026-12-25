// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// drive stands for {D} in the fixtures: an absolute path needs a drive
// letter on Windows.
func drive() string {
	if runtime.GOOS == "windows" {
		return "C:"
	}

	return ""
}

func report(t *testing.T, json string, exit int, log string) string {
	t.Helper()

	json = strings.ReplaceAll(json, "{D}", drive())
	dir := t.TempDir()

	in := filepath.Join(dir, "issues.json")
	if json != "" {
		if err := os.WriteFile(in, []byte(json), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	logFile := filepath.Join(dir, "log")
	if err := os.WriteFile(logFile, []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(dir, "report.txt")
	if err := run(in, exit, logFile, drive()+"/ws", out); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}

type reportCase struct {
	name, json string
	exit       int
	log, want  string
	prefix     bool // The report only starts with want.
}

func (tc reportCase) check(t *testing.T) {
	t.Helper()

	got := report(t, tc.json, tc.exit, tc.log)
	want := strings.ReplaceAll(tc.want, "{D}", drive())

	if got != want && (!tc.prefix || !strings.HasPrefix(got, want)) {
		t.Errorf("report = %q, want %q (prefix: %t)", got, want, tc.prefix)
	}
}

func TestReport(t *testing.T) {
	t.Parallel()

	for _, tc := range []reportCase{
		{
			name: "clean",
			json: `{"Issues":null,"Report":{}}`,
			want: "",
		},
		{
			name: "issues sorted, relative to the base",
			json: `{"Issues":[
				{"FromLinter":"unused","Text":"func f is unused","Pos":{"Filename":"{D}/ws/p/b.go","Line":3,"Column":6}},
				{"FromLinter":"errcheck","Text":"unchecked","Pos":{"Filename":"{D}/ws/p/a.go","Line":10,"Column":2}}
			]}`,
			exit: 1,
			want: "p/a.go:10:2: unchecked (errcheck)\np/b.go:3:6: func f is unused (unused)\n",
		},
		{
			name: "findings outside the base (dependencies) dropped",
			json: `{"Issues":[
				{"FromLinter":"errcheck","Text":"unchecked","Pos":{"Filename":"{D}/ws/p/a.go","Line":10,"Column":2}},
				{"FromLinter":"errcheck","Text":"unchecked",
					"Pos":{"Filename":"{D}/execroot/external/dep/d.go","Line":4,"Column":2}},
				{"FromLinter":"govet","Text":"bad","Pos":{"Filename":"{D}/ws2/x.go","Line":1,"Column":1}}
			]}`,
			exit: 1,
			want: "p/a.go:10:2: unchecked (errcheck)\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tc.check(t)
		})
	}
}

// TestReportIncomplete has a case for each way in which a run doesn't complete.
// An empty report would pass as "no issues".
func TestReportIncomplete(t *testing.T) {
	t.Parallel()

	const clean = `{"Issues":[],"Report":{}}`

	for _, tc := range []reportCase{
		{
			name: "dependency that did not type-check",
			json: `{"Issues":[
				{"FromLinter":"typecheck","Text":"undefined: rand.New",
					"Pos":{"Filename":"{D}/execroot/external/dep/d.go","Line":122,"Column":21}}
			]}`,
			exit: 1,
			want: "golangci-lint did not complete: a dependency did not type-check: " +
				"{D}/execroot/external/dep/d.go:122:21: undefined: rand.New\n",
		},
		{
			name: "failed run",
			json: clean,
			exit: 3,
			log:  "Error: unknown linters\n",
			want: "golangci-lint did not complete: exit status 3\nError: unknown linters\n",
		},
		{
			name:   "no output",
			want:   "golangci-lint did not complete: open",
			prefix: true,
		},
		{
			name:   "unreadable output",
			json:   `{"Issues":[`,
			want:   "golangci-lint did not complete: unreadable JSON output: ",
			prefix: true,
		},
		{
			name: "error in the report",
			json: `{"Issues":[],"Report":{"Error":"context loading failed"}}`,
			exit: 1,
			want: "golangci-lint did not complete: context loading failed\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tc.check(t)
		})
	}
}
