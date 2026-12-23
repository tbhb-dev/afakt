// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package check_test

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmd/af/kb/check"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
)

const (
	ruleName = "page.check"
	oldPage  = "old.md"
)

//nolint:exhaustruct_v5 // Tests supply only the fields used by the command.
func TestCheck(t *testing.T) {
	t.Parallel()

	rules, err := kblint.NewSet(kblint.Rule{
		Name: ruleName, Level: kblint.Error, Check: kblint.SchemaCheck{},
		Summary: "summary", Why: "reason", Fix: "Correct the page.",
	})
	if err != nil {
		t.Fatal(err)
	}

	base := &kb.Corpus{Pages: []*kb.Page{{Path: oldPage, Source: []byte("a\néx")}}}
	problem := kblint.Problem{
		Page: oldPage, At: kb.Span{Start: 4, End: 5},
		Message: "bad\n\x1b" + strings.Repeat("é", 250), Allowed: []string{"yes", "no"},
		Related: []kblint.Related{{Page: oldPage, At: kb.Span{Start: 2, End: 4}, Note: "see"}},
	}
	first := kblint.Finding{Rule: ruleName, Level: kblint.Error, Problem: problem}
	second := kblint.Finding{
		Rule: ruleName, Level: kblint.Advice,
		Page: "new.md", Message: "missing",
	}

	for _, format := range []string{cmdutil.ModePlain, cmdutil.ModeJSON} {
		t.Run(format, func(t *testing.T) {
			t.Parallel()

			run := runner{rules: rules, format: format}
			run.checkFindings(t, base, first, second)
			run.checkStatus(t, base, second)
		})
	}
}

type runner struct {
	rules  *kblint.Set
	format string
}

func (r runner) checkFindings(t *testing.T, base *kb.Corpus, first, second kblint.Finding) {
	t.Helper()

	out, status, diagnostic := r.execute(t, base, first, second)
	expect(t, out, oldPage, "new.md", ruleName, "Use one of: yes, no.", "Correct the page.")
	expect(t, out, "bad  "+strings.Repeat("é", 195))

	if status != 1 || !strings.Contains(diagnostic, "findings") ||
		strings.ContainsAny(out, "\x1b\r") || strings.Contains(out, strings.Repeat("é", 196)) {
		t.Errorf("unexpected result: %d %s %s", status, diagnostic, out)
	}

	checkPositions(t, r.format, out)
}

func expect(t *testing.T, out string, expected ...string) {
	t.Helper()

	for _, value := range expected {
		if !strings.Contains(out, value) {
			t.Errorf("missing %q in %s", value, out)
		}
	}
}

func checkPositions(t *testing.T, format, out string) {
	t.Helper()

	if format == cmdutil.ModeJSON {
		if !json.Valid([]byte(out)) {
			t.Error("invalid JSON report")
		}

		expect(t, out, `"line":2,"column":2,"page":"old.md","end":{"line":2,"column":3}`,
			`"page":"new.md","rule"`, `"line":2,"column":1,"page":"old.md"`,
			`"pages_checked":396,"errors":1,"advice":1,"findings_shown":2`)
	} else {
		expect(t, out, "2:2 error", "  advice page.check", "2 pages. Checked 396 pages.")
	}
}

func (r runner) checkStatus(t *testing.T, base *kb.Corpus, second kblint.Finding) {
	t.Helper()

	advice, status, _ := r.execute(t, nil, second)
	if status != 0 || !strings.Contains(advice, "base") {
		t.Errorf("advice or skipped scopes: %d %s", status, advice)
	}

	empty, status, _ := r.execute(t, base)
	if status != 0 || strings.Count(empty, "\n") != 1 {
		t.Errorf("empty report: %d %s", status, empty)
	}
}

func (r runner) execute(
	t *testing.T,
	base *kb.Corpus,
	findings ...kblint.Finding,
) (string, int, string) {
	t.Helper()

	var out, stderr bytes.Buffer

	mode := cmdutil.OutputMode{Format: r.format, Agent: false}
	load := func(_ context.Context, dir, commit string, staged bool, pages []string) (
		kblint.Report, *kb.Corpus, *kb.Corpus, error,
	) {
		if dir != "." || commit != "main" || !staged ||
			!slices.Equal(pages, []string{oldPage}) {
			t.Errorf("unexpected load inputs: %s %s %v %v", dir, commit, staged, pages)
		}

		report := kblint.Report{Pages: 396, Findings: findings, Skipped: nil}
		if base == nil {
			report.Skipped = []kblint.Scope{kblint.BaseScope}
		}

		return report, &kb.Corpus{Pages: nil}, base, nil
	}
	deps := factory.Factory{Stdout: &out, Stderr: &stderr, Getenv: nil, Version: "test"}
	chooseMode := func() (cmdutil.OutputMode, error) { return mode, nil }
	cmd := check.NewCmdCheck(deps, chooseMode, load, r.rules)
	cmd.SetArgs([]string{"--base", "main", "--staged", oldPage})
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	status := cmdutil.Exit(cmd.ExecuteContext(t.Context()), &stderr, mode)

	return out.String(), status, stderr.String()
}
