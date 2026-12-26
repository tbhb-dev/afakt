// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package check_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmd/af/kb/check"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
)

const (
	checkout = "/repo"
	edited   = "a.md"
	editCall = `{"hook_event_name":"PostToolUse","cwd":"/work","duration_ms":3595000.5,` +
		`"tool_input":{"file_path":"/repo/a.md"},"tool_response":["ignored"]}`
	replaceCall = `{"hookEventName":"PostToolUse","cwd":"/work","duration_ms":3595000,` +
		`"toolCall":{"args":{"Path":"/repo/a.md"}},"result":"done"}`
	clean = "af kb check: no mistakes. Checked the links, relations, IDs, " +
		"and rule citations of 5 pages, and the fields and sections of the changed ones.\n"
	unchecked = "On pages that didn't change, this covers links, relations, IDs, " +
		"and rule citations, but not fields and sections.\n"
	silent = "{}\n"
	hint   = "The check can't tell whether your last change caused them. " +
		"If the total is higher than in the answer before, something since then did.\n" +
		"`af kb check --base \"\" --plain --all` in /repo shows them.\n"
)

//nolint:exhaustruct_v5 // Tests supply only the fields used by the command.
func runHook(
	t *testing.T, input io.Reader, load check.Load, changed check.Changed, args ...string,
) (string, string, int) {
	t.Helper()

	var out, stderr bytes.Buffer

	mode := func() (cmdutil.OutputMode, error) {
		t.Error("the hook read the output mode")

		return cmdutil.OutputMode{}, nil
	}
	root := new(cobra.Command)
	root.SilenceErrors, root.SilenceUsage = true, true
	cmdutil.RegisterOutputFlags(root)
	root.AddCommand(check.NewCmdCheck(
		factory.Factory{Stdout: &out, Stderr: &stderr}, mode, load, changed, ruleSet(t),
	))
	root.SetIn(input)
	root.SetArgs(append([]string{"check", "--format", "hook"}, args...))
	status := cmdutil.Exit(root.ExecuteContext(t.Context()), &stderr, cmdutil.OutputMode{})

	return out.String(), stderr.String(), status
}

func checkSelected(t *testing.T, selected func(string) bool) {
	t.Helper()

	if !selected(edited) || selected("b.md") {
		t.Error("the schema rules don't check exactly the changed page")
	}
}

// answerCall runs the hook after a call that edited a.md in a checkout at root.
func answerCall(
	t *testing.T, call, root string, failure error, findings ...kblint.Finding,
) string {
	t.Helper()

	load := func(
		_ context.Context, dir, tree, base string, staged bool, pages []string,
		selected func(string) bool,
	) (kblint.Report, *kb.Corpus, *kb.Corpus, error) {
		checkSelected(t, selected)

		if dir != root || tree+base != "" || staged || len(pages) != 0 {
			t.Errorf("unexpected load inputs: %s %s %s %v %v", dir, tree, base, staged, pages)
		}

		return kblint.Report{
			Pages: 5, Findings: findings, Skipped: []kblint.Scope{kblint.BaseScope},
		}, nil, nil, failure
	}
	changed := func(_ context.Context, dir, file string, since time.Time) (
		string, func(string) bool,
	) {
		// The hook adds five seconds to the call's duration, which makes an hour.
		ago := time.Since(since).Truncate(time.Minute)
		if dir != "/work" || file != "/repo/a.md" || ago != time.Hour {
			t.Errorf("unexpected change: %q %q %v", dir, file, since)
		}

		return root, func(page string) bool { return page == edited }
	}

	out, stderr, status := runHook(t, strings.NewReader(call), load, changed)
	if status != 0 || stderr != "" {
		t.Errorf("status %d: %s", status, stderr)
	}

	return out
}

//nolint:exhaustruct_v5 // Tests supply only the fields used by the command.
func mistake(level kblint.Level, page string, related ...kblint.Related) kblint.Finding {
	return kblint.Finding{
		Rule: ruleName, Level: level, Page: page, Message: "Bad.", Related: related,
	}
}

//nolint:exhaustruct_v5 // The hook selects findings by the pages they mention.
func TestCitationSelection(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(check *rapid.T) {
		count := rapid.IntRange(1, 20).Draw(check, "other errors")
		citation := mistake(kblint.Error, "guide.md", kblint.Related{Page: edited})
		citation.Rule = "rule.invalid-citation"
		citation.Message = "Rule topic-001 is retired."
		items := []kblint.Finding{citation}

		for index := range count {
			items = append(items, mistake(kblint.Error, fmt.Sprintf("other-%d.md", index)))
		}

		items = rapid.Permutation(items).Draw(check, "findings")
		out := answerCall(t, editCall, checkout, nil, items...)
		expect(t, out, `\nguide.md\n  error rule.invalid-citation: Rule topic-001 is retired.`,
			fmt.Sprintf("Not shown here: %d finding", count))

		if strings.Contains(out, "error "+string(ruleName)) {
			check.Fatalf("unrelated error shown: %s", out)
		}
	})
}

//nolint:exhaustruct_v5 // Tests supply only the fields used by the command.
func TestHookAnswers(t *testing.T) {
	t.Parallel()

	advice := mistake(kblint.Advice, "e.md")

	for _, row := range []struct {
		name, root, text string
		failure          error
		findings         []kblint.Finding
	}{
		{name: "nothing changed"},
		{
			name: "no findings", root: checkout,
			text: clean,
		},
		{
			name: "advice elsewhere", root: checkout, findings: []kblint.Finding{advice},
			text: clean,
		},
		{
			name: "interrupted", root: checkout,
			failure: errors.Join(fs.ErrPermission, context.Canceled),
			text: "af kb check failed, so nothing checked your change: permission denied context canceled\n" +
				"Run `bazel test //docs:kb_check_test` instead.\n",
		},
		{
			name: "mixed", root: checkout,
			findings: []kblint.Finding{
				mistake(kblint.Advice, edited), mistake(kblint.Error, "b.md"),
				mistake(kblint.Error, "c.md", kblint.Related{Page: edited}),
				mistake(kblint.Error, "d.md"), advice,
			},
			text: "af kb check: 3 errors and 1 advice on 4 pages. Checked 5 pages.\n" +
				"c.md\n  error page.check: Bad. Correct the page.\n" +
				"a.md\n  advice page.check: Bad. Correct the page.\n" +
				unchecked + "Not shown here: 2 findings on b.md, d.md.\n" + hint,
		},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()

			want := silent
			if row.text != "" {
				want = `{"hookSpecificOutput":{"additionalContext":` + strconv.Quote(row.text) +
					`,"hookEventName":"PostToolUse"}}` + "\n"
			}

			got := answerCall(t, editCall, row.root, row.failure, row.findings...)
			if got != want {
				t.Errorf("got  %s\nwant %s", got, want)
			}
		})
	}
}

func TestHookAntigravity(t *testing.T) {
	t.Parallel()

	replace := func(text string) string {
		return `{"overwriteResult":` + strconv.Quote(text) + "}\n"
	}

	for _, row := range []struct{ old, new, root, want string }{
		{"", "", checkout, replace("done\n\n" + clean)},
		{`"done"`, `""`, checkout, replace(clean)},
		{`,"result":"done"`, "", checkout, silent},
		{`"done"`, `"done","error":"failed"`, checkout, silent},
		{"", "", "", silent},
	} {
		call := strings.Replace(replaceCall, row.old, row.new, 1)

		got := answerCall(t, call, row.root, nil)
		if got != row.want {
			t.Errorf("%s:\ngot  %s\nwant %s", call, got, row.want)
		}
	}
}

func TestHookLimit(t *testing.T) {
	t.Parallel()

	const (
		pages = 100
		long  = 1100
	)

	wide := strings.Repeat("€", 190) // Three bytes each.

	for _, row := range []struct {
		name, root, suffix string
		want               []string
	}{
		{"many findings", checkout, "", []string{
			" on a.md, other-0.md,", "other-8.md, and others.", " in /repo shows",
		}},
		{"long names", checkout, wide, []string{
			"\\na.md\\n", " on a.md, other-0.md", ", and others.", " in /repo shows",
		}},
		{"long root", "/" + strings.Repeat("r", long), "", []string{
			"other-8.md, and others.", " in the checkout of the change shows",
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()

			findings := make([]kblint.Finding, 0, 2*pages)
			for index := range pages {
				findings = append(findings, mistake(kblint.Error, edited),
					mistake(kblint.Error, fmt.Sprintf("other-%d.md%s", index, row.suffix)))
			}

			out := answerCall(t, replaceCall, row.root, nil, findings...)
			expect(t, out, row.want...)
			shown := strings.Count(out, "error page.check")
			expect(t, out, "check: 200 errors and 0 advice on 101 pages.",
				fmt.Sprintf("Not shown here: %d findings", 200-shown))

			var answer struct {
				Text string `json:"overwriteResult"`
			}

			err := json.Unmarshal([]byte(out), &answer)

			size := len(strings.TrimPrefix(answer.Text, "done\n\n"))
			if err != nil || size < 3400 || size > 4000 {
				t.Errorf("%d bytes, %v: %s", size, err, out)
			}
		})
	}
}

func TestHookUsage(t *testing.T) {
	t.Parallel()

	const (
		badInput = "needs the JSON of a post-edit hook"
		badArgs  = "takes no other flags and no pages"
	)

	for _, row := range []struct {
		input, want string
		args        []string
	}{
		{"", badInput, nil},
		{"text", badInput, nil},
		{"{}", badInput, nil},
		{editCall + editCall, badInput, nil},
		{strings.Replace(editCall, "Post", "Pre", 1), badInput, nil},
		{strings.Replace(replaceCall, "Post", "Pre", 1), badInput, nil},
		{strings.Replace(replaceCall, "hookEventName", "hook_event_name", 1), badInput, nil},
		{editCall, badArgs, []string{"--json"}},
		{editCall, badArgs, []string{"--all"}},
		{editCall, badArgs, []string{edited}},
	} {
		out, stderr, status := runHook(t, strings.NewReader(row.input), nil, nil, row.args...)
		if status != 1 || out != "" || !strings.Contains(stderr, row.want) {
			t.Errorf("%q %v: status %d, %q, %q", row.input, row.args, status, out, stderr)
		}
	}
}

// FuzzHook checks that every input gives one JSON object or the usage error.
//
//nolint:exhaustruct_v5 // The hook uses only these fields.
func FuzzHook(f *testing.F) {
	load := func(
		context.Context, string, string, string, bool, []string, func(string) bool,
	) (kblint.Report, *kb.Corpus, *kb.Corpus, error) {
		return kblint.Report{Pages: 1}, new(kb.Corpus), nil, nil
	}
	changed := func(context.Context, string, string, time.Time) (string, func(string) bool) {
		return checkout, nil
	}

	f.Fuzz(func(t *testing.T, input string) {
		out, stderr, status := runHook(t, strings.NewReader(input), load, changed)

		var answer map[string]any

		switch {
		case status == 0 && stderr == "" && json.Unmarshal([]byte(out), &answer) == nil &&
			answer != nil:
		case status == 1 && out == "" && strings.Contains(stderr, "needs the JSON"):
		default:
			t.Errorf("%q: status %d, %q, %q", input, status, out, stderr)
		}
	})
}
