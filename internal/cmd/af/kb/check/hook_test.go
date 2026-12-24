// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package check_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmd/af/kb/check"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
)

const (
	checkout = "/repo"
	edited   = "a.md"
	editCall = `{"hook_event_name":"PostToolUse","tool_input":{"file_path":"/repo/a.md"},` +
		`"tool_response":["ignored"]}`
	hint = "The check can't tell whether your last change caused them. " +
		"If the total is higher than in the answer before, something since then did.\n" +
		"`af kb check --base \"\" --plain --all` in /repo shows them.\n"
)

//nolint:exhaustruct_v5 // Tests supply only the fields used by the command.
func runHook(
	t *testing.T, input string, load check.Load, changed check.Changed, args ...string,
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
	root.SetIn(strings.NewReader(input))
	root.SetArgs(append([]string{"check", "--format", "hook"}, args...))
	status := cmdutil.Exit(root.ExecuteContext(t.Context()), &stderr, cmdutil.OutputMode{})

	return out.String(), stderr.String(), status
}

// answerEdit runs the hook after an edit of a.md in a checkout at root.
func answerEdit(t *testing.T, root string, failure error, findings ...kblint.Finding) string {
	t.Helper()

	load := func(_ context.Context, dir, tree, base string, staged bool, pages []string) (
		kblint.Report, *kb.Corpus, *kb.Corpus, error,
	) {
		if dir != checkout || tree+base != "" || staged || len(pages) != 0 {
			t.Errorf("unexpected load inputs: %s %s %s %v %v", dir, tree, base, staged, pages)
		}

		return kblint.Report{
			Pages: 5, Findings: findings, Skipped: []kblint.Scope{kblint.BaseScope},
		}, nil, nil, failure
	}
	changed := func(_ context.Context, file string) (string, func(string) bool) {
		if file != "/repo/a.md" {
			t.Errorf("unexpected file: %q", file)
		}

		return root, func(page string) bool { return page == edited }
	}

	out, stderr, status := runHook(t, editCall, load, changed)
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
			text: "af kb check: no mistakes on any of 5 pages.\n",
		},
		{
			name: "advice elsewhere", root: checkout, findings: []kblint.Finding{advice},
			text: "af kb check: no mistakes on any of 5 pages.\n",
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
				"Not shown here: 2 findings on b.md, d.md.\n" + hint,
		},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()

			want := "{}\n"
			if row.text != "" {
				want = `{"hookSpecificOutput":{"additionalContext":` + strconv.Quote(row.text) +
					`,"hookEventName":"PostToolUse"}}` + "\n"
			}

			got := answerEdit(t, row.root, row.failure, row.findings...)
			if got != want {
				t.Errorf("got  %s\nwant %s", got, want)
			}
		})
	}
}

func TestHookLimit(t *testing.T) {
	t.Parallel()

	const pages = 100

	findings := make([]kblint.Finding, 0, 2*pages)
	for index := range pages {
		findings = append(findings, mistake(kblint.Error, edited),
			mistake(kblint.Error, fmt.Sprintf("other-%d.md", index)))
	}

	out := answerEdit(t, checkout, nil, findings...)
	expect(t, out, "check: 200 errors and 0 advice on 101 pages.", " on a.md, other-0.md,",
		"other-8.md, and others.")

	if len(out) < 3900 || len(out) >= 4200 {
		t.Errorf("%d bytes: %s", len(out), out)
	}

	shown := strings.Count(out, "error page.check")
	expect(t, out, fmt.Sprintf("Not shown here: %d findings", 200-shown))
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
		{editCall, badArgs, []string{"--json"}},
		{editCall, badArgs, []string{"--all"}},
		{editCall, badArgs, []string{edited}},
	} {
		out, stderr, status := runHook(t, row.input, nil, nil, row.args...)
		if status != 1 || out != "" || !strings.Contains(stderr, row.want) {
			t.Errorf("%q %v: status %d, %q, %q", row.input, row.args, status, out, stderr)
		}
	}
}
