// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"errors"
	"io/fs"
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

// report returns the report, or the error if there is none.
func report(t *testing.T, json string, exit int, log string) (string, error) {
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
	failed := run(in, exit, logFile, drive()+"/ws", out)

	data, err := os.ReadFile(out)
	if failed != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("a failed run left a report %q (%v)", data, err)
		}

		return "", failed
	}

	if err != nil {
		t.Fatal(err)
	}

	return string(data), nil
}

type reportCase struct {
	name, json string
	exit       int
	log, want  string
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

			got, err := report(t, tc.json, tc.exit, tc.log)
			if err != nil || got != tc.want {
				t.Errorf("report = %q, %v, want %q", got, err, tc.want)
			}
		})
	}
}

// TestReportIncomplete has a case for each way in which a run doesn't complete. It
// must fail and leave no report: an empty one would pass as "no issues", and Bazel
// would keep any other.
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
			want: "a dependency did not type-check: " +
				"{D}/execroot/external/dep/d.go:122:21: undefined: rand.New",
		},
		{
			name: "crash",
			json: clean,
			exit: 2,
			log:  "fatal error: concurrent map read and map write\n\ngoroutine 919 [running]:\n",
			want: "exit status 2\nfatal error: concurrent map read and map write\n\ngoroutine 919",
		},
		{
			name: "rejected config",
			exit: 3,
			log:  "Error: unknown linters\n",
			want: "exit status 3\nError: unknown linters",
		},
		{
			name: "no output",
			want: "open",
		},
		{
			name: "unreadable output",
			json: `{"Issues":[`,
			want: "unreadable JSON output: ",
		},
		{
			name: "error in the report",
			json: `{"Issues":[],"Report":{"Error":"context loading failed"}}`,
			exit: 1,
			want: "context loading failed",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := report(t, tc.json, tc.exit, tc.log)
			want := "golangci-lint did not complete: " + strings.ReplaceAll(tc.want, "{D}", drive())

			if !errors.Is(err, errIncomplete) || !strings.HasPrefix(err.Error(), want) {
				t.Errorf("error = %v, want %q", err, want)
			}
		})
	}
}
