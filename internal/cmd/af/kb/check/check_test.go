// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package check_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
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

	base := &kb.Corpus{Pages: []*kb.Page{
		{Path: oldPage, Source: []byte("a\r\néx")},
		{Path: "new.md", Source: []byte("no location")},
	}}
	problem := kblint.Problem{
		Page: oldPage, At: kb.Span{Start: 5, End: 6},
		Message: "bad\n\x1b" + strings.Repeat("é", 250), Allowed: []string{"yes", "no"},
		Related: []kblint.Related{
			{Page: oldPage, At: kb.Span{Start: 3, End: 5}, Note: "see\x1b\r"},
			{Page: "other\x1b.md", Note: "check"},
		},
	}
	first := kblint.Finding{Rule: ruleName, Level: kblint.Error, Problem: problem}
	second := kblint.Finding{
		Rule: ruleName, Level: kblint.Advice,
		Page: "new.md", Message: "missing",
	}

	for _, format := range []string{cmdutil.ModePlain, cmdutil.ModeJSON} {
		t.Run(format, func(t *testing.T) {
			t.Parallel()

			run := runner{rules: rules, format: format, all: false}
			run.checkFindings(t, base, first, second)
			run.checkStatus(t, base, second)
		})
	}
}

type runner struct {
	rules  *kblint.Set
	format string
	all    bool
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
			`"note":"see  "`, `"page":"other .md"`,
			`"pages_checked":396,"errors":1,"advice":1,"findings_shown":2`)
	} else {
		expect(t, out, "2:2 error", "  advice page.check",
			"2 pages. Checked 396 pages.", "1 error and")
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

		return report, &kb.Corpus{Pages: nil, SitePages: nil}, base, nil
	}
	deps := factory.Factory{Stdout: &out, Stderr: &stderr, Getenv: nil, Version: "test"}
	chooseMode := func() (cmdutil.OutputMode, error) { return mode, nil }
	cmd := check.NewCmdCheck(deps, chooseMode, load, r.rules)
	args := []string{"--base", "main", "--staged", oldPage}

	if r.all {
		args = append(args, "--all")
	}

	cmd.SetArgs(args)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	status := cmdutil.Exit(cmd.ExecuteContext(t.Context()), &stderr, mode)

	return out.String(), status, stderr.String()
}

//nolint:exhaustruct_v5 // The fixtures populate only report fields.
func TestReportLimit(t *testing.T) {
	t.Parallel()

	set, err := kblint.NewSet(kblint.Rule{
		Name: ruleName, Level: kblint.Error, Check: kblint.SchemaCheck{},
		Summary: "summary", Why: "reason", Fix: "Correct the page.",
	})
	if err != nil {
		t.Fatal(err)
	}

	item := kblint.Finding{
		Rule: ruleName, Level: kblint.Error, Page: oldPage, Message: strings.Repeat("x", 180),
	}

	for _, format := range []string{cmdutil.ModePlain, cmdutil.ModeJSON} {
		t.Run(format, func(t *testing.T) {
			t.Parallel()

			limited := runner{rules: set, format: format, all: false}
			full := runner{rules: set, format: format, all: true}

			var findings []kblint.Finding

			for {
				findings = append(findings, item)
				out, _, _ := full.execute(t, nil, findings...)

				if len(out) > 8000 {
					findings = findings[:len(findings)-1]

					break
				}
			}

			near, _, _ := limited.execute(t, nil, findings...)
			want, _, _ := full.execute(t, nil, findings...)

			if near != want || len(near) < 7500 || len(near) > 8000 {
				t.Fatalf("near limit: %d bytes", len(near))
			}

			limited.checkLimit(t, full, slices.Repeat(findings, 4), false)

			huge := item
			huge.Allowed = slices.Repeat([]string{strings.Repeat("x", 200)}, 50)
			limited.checkLimit(t, full, []kblint.Finding{huge, item}, true)
		})
	}
}

func (r runner) checkLimit(t *testing.T, full runner, findings []kblint.Finding, none bool) {
	t.Helper()

	out, status, _ := r.execute(t, nil, findings...)
	unlimited, fullStatus, _ := full.execute(t, nil, findings...)

	if len(out) > 8000 || len(unlimited) <= 8000 || status != 1 || fullStatus != 1 {
		t.Fatalf("limited: %d bytes, status %d; full: %d bytes, status %d",
			len(out), status, len(unlimited), fullStatus)
	}

	expect(t, out, "--all")

	marker := "error page.check:"
	if r.format == cmdutil.ModeJSON {
		marker = `"rule":"page.check"`
	}

	shown := strings.Count(out, marker)
	if shown >= len(findings) || (shown == 0) != none {
		t.Fatalf("shown %d of %d findings", shown, len(findings))
	}

	if strings.Count(unlimited, marker) != len(findings) || strings.Contains(unlimited, "--all") {
		t.Fatal("incomplete unlimited report")
	}

	checkReportCounts(t, r.format, out, unlimited, shown, len(findings))
}

func checkReportCounts(t *testing.T, format, out, unlimited string, shown, total int) {
	t.Helper()

	if format == cmdutil.ModeJSON {
		if !json.Valid([]byte(out)) || !json.Valid([]byte(unlimited)) {
			t.Fatal("invalid JSON")
		}

		expect(t, out, fmt.Sprintf(`"findings_shown":%d,"findings_total":%d`, shown, total))
	} else {
		expect(t, out, fmt.Sprintf("Showing %d of %d findings.", shown, total))

		if shown > 0 && !strings.HasSuffix(out, "Correct the page.\n") {
			t.Fatal("partial text finding")
		}
	}
}
