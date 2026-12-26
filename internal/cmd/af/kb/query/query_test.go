// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package query_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmd/af/kb/query"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kbquery"
)

const (
	limit  = 8000
	all    = "--all"
	filter = "type:Fruit"
	second = "tag:red"
)

func noEnv(string) string { return "" }

// execute runs the command and returns its standard output, diagnostic and status.
func execute(t *testing.T, format string, run query.Run, args ...string) (string, string, int) {
	t.Helper()

	var stdout, stderr bytes.Buffer

	mode := cmdutil.OutputMode{Format: format, Agent: false}
	deps := factory.Factory{Stdout: &stdout, Stderr: &stderr, Getenv: noEnv, Version: "test"}
	cmd := query.NewCmdQuery(deps, func() (cmdutil.OutputMode, error) { return mode, nil }, run)
	cmd.SetArgs(args)
	cmd.SetFlagErrorFunc(cmdutil.FlagErrorFunc)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	status := cmdutil.Exit(cmd.ExecuteContext(t.Context()), &stderr, mode)

	return stdout.String(), stderr.String(), status
}

func finds(answer kbquery.Answer) query.Run {
	return func(context.Context, string, string, []string) (kbquery.Answer, error) {
		return answer, nil
	}
}

func TestOutput(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("é", 300)

	for name, row := range map[string]struct {
		answer     kbquery.Answer
		text, json string
	}{
		"results": {
			kbquery.Answer{Read: 3, Unmatched: nil, Unreadable: []string{"bad\x1b.md"}, Results: []kbquery.Result{
				{ID: "id\x1b1", Path: "a.md", Type: "Fruit", Status: "ri\x1bpe", Title: "A\x1bpple", Description: long, Lines: nil},
				{ID: "", Path: "b.md", Type: "", Status: "", Title: "b.md", Description: "", Lines: nil},
			}},
			"2 results. Read 3 files.\n" +
				"Can't read 1 file. Run `af kb check` to see why.\n  bad\\x1b.md\n" +
				"A\\x1bpple\n  Fruit, ri\\x1bpe, id\\x1b1\n  a.md\n  " + long + "\n" +
				"b.md\n  no type, no status, no ID\n  b.md\n",
			`{"schema_version":"v1","files_read":3,"results_total":2,"results_shown":2,` +
				`"unmatched_filters":[],"unreadable_total":1,"unreadable":["bad\u001b.md"],"results":[` +
				`{"id":"id\u001b1","path":"a.md","type":"Fruit","status":"ri\u001bpe","title":"A\u001bpple","description":"` +
				long + `"},{"id":"","path":"b.md","type":"","status":"","title":"b.md","description":""}]}` + "\n",
		},
		"nothing": {
			kbquery.Answer{Read: 1, Unmatched: []string{"tag:\x1b"}, Unreadable: nil, Results: nil},
			"0 results. Read 1 file.\nNo file has tag:\\x1b.\n",
			`{"schema_version":"v1","files_read":1,"results_total":0,"results_shown":0,` +
				`"unmatched_filters":["tag:\u001b"],"unreadable_total":0,"unreadable":[],"results":[]}` + "\n",
		},
	} {
		for format, want := range map[string]string{
			cmdutil.ModePlain: row.text, cmdutil.ModeHuman: row.text, cmdutil.ModeJSON: row.json,
		} {
			got, diagnostic, status := execute(t, format, finds(row.answer))
			if got != want || diagnostic != "" || status != 0 {
				t.Errorf("%s as %s: status %d, %s\ngot  %s\nwant %s",
					name, format, status, diagnostic, got, want)
			}
		}
	}
}

func TestText(t *testing.T) {
	t.Parallel()

	//nolint:exhaustruct_v5 // Only the lines matter here.
	answer := finds(kbquery.Answer{Results: []kbquery.Result{
		{Path: "a.md", Lines: []kb.Line{{Key: "r\x1b", Text: "must: x\x1b"}}},
	}})

	for format, want := range map[string]string{
		cmdutil.ModePlain: "a.md\n    r\\x1b: must: x\\x1b\n",
		cmdutil.ModeJSON:  `"lines":[{"key":"r\u001b","text":"must: x\u001b"}]`,
	} {
		with, _, _ := execute(t, format, answer, "--text")
		without, _, _ := execute(t, format, answer)

		if !strings.Contains(with, want) || strings.Contains(without, "must") ||
			strings.Contains(without, "lines") {
			t.Errorf("%s: got %s, and without --text %s", format, with, without)
		}
	}
}

// numbered counts down in paths and titles, so 0001 marks the last one of each.
func numbered(unreadable, results int) kbquery.Answer {
	answer := kbquery.Answer{Read: results, Unreadable: nil, Unmatched: nil, Results: nil}
	for i := range unreadable {
		answer.Unreadable = append(answer.Unreadable, fmt.Sprintf("bad-%04d.md", unreadable-i))
	}

	for index := range results {
		answer.Results = append(answer.Results, kbquery.Result{
			ID:          "",
			Path:        "page.md",
			Type:        "Fruit",
			Status:      "",
			Title:       fmt.Sprintf("title-%04d", results-index),
			Description: strings.Repeat("x", 100),
			Lines:       nil,
		})
	}

	return answer
}

func TestLimit(t *testing.T) {
	t.Parallel()

	for _, format := range []string{cmdutil.ModePlain, cmdutil.ModeJSON} {
		for _, row := range []struct {
			unreadable, results int
			some                bool // Whether some results fit.
		}{{0, 500, true}, {2000, 5, false}, {100, 500, true}} {
			t.Run(fmt.Sprint(format, row), func(t *testing.T) {
				t.Parallel()

				answer := finds(numbered(row.unreadable, row.results))
				got, _, status := execute(t, format, answer)
				paths, shown := strings.Count(got, "bad-"), strings.Count(got, "title-")

				if status != 0 || len(got) > limit || len(got) < limit-300 ||
					!strings.HasSuffix(got, "\n") {
					t.Errorf("status %d, %d bytes", status, len(got))
				}

				if (shown > 0) != row.some || row.some && paths != row.unreadable {
					t.Errorf("%d paths and %d results", paths, shown)
				}

				checkCounts(t, format, got, row.unreadable, row.results, shown)

				full, _, _ := execute(t, format, answer, all)
				checkFull(t, full, row.unreadable)
			})
		}
	}
}

func checkFull(t *testing.T, got string, unreadable int) {
	t.Helper()

	if !strings.Contains(got, "title-0001") || strings.Contains(got, all) ||
		strings.Count(got, "bad-") != unreadable {
		t.Error("incomplete with --all")
	}
}

func checkCounts(t *testing.T, format, got string, unreadable, results, shown int) {
	t.Helper()

	want := fmt.Sprintf("%d results. Read %d files. Showing %d. Add a filter, or use --all.\n",
		results, results, shown)

	if format == cmdutil.ModeJSON {
		want = fmt.Sprintf(`"results_total":%d,"results_shown":%d,`+
			`"hint":"Add a filter, or use --all.","unmatched_filters":[],"unreadable_total":%d,`,
			results, shown, unreadable)

		if !json.Valid([]byte(got)) {
			t.Error("invalid JSON")
		}
	}

	if !strings.Contains(got, want) {
		t.Errorf("no %q in %.200s", want, got)
	}
}

func TestArguments(t *testing.T) {
	t.Parallel()

	for _, row := range []struct {
		args []string
		tree string
		err  error
		want string // The diagnostic.
	}{
		{[]string{filter, second}, "", nil, ""},
		{[]string{"--root", "tree", filter, second}, "tree", nil, ""},
		{[]string{"--root", ""}, "", nil, "error: usage: --root requires a directory\n"},
		{
			[]string{filter, second},
			"",
			errors.Join(&kbquery.UsageError{Message: "no such filter"}),
			"error: usage: no such filter\n",
		},
		{[]string{filter, second}, "", errors.ErrUnsupported, "error: failure: query pages: unsupported operation\n"},
	} {
		run := func(_ context.Context, dir, tree string, filters []string) (kbquery.Answer, error) {
			if dir != "." || tree != row.tree || !slices.Equal(filters, []string{filter, second}) {
				t.Errorf("%q: got %q, %q, %q", row.args, dir, tree, filters)
			}

			return numbered(0, 0), row.err
		}

		out, diagnostic, status := execute(t, cmdutil.ModePlain, run, row.args...)
		if diagnostic != row.want || (status == 1) != (row.want != "") ||
			(out == "") != (row.want != "") {
			t.Errorf("%q: status %d, %q, %q", row.args, status, diagnostic, out)
		}
	}
}
