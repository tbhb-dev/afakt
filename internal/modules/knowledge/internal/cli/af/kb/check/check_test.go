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

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/cli/af/kb/check"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/lint"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

const (
	ruleName = "page.check"
	oldPage  = "old.md"
	pageFix  = "Correct the page."
)

//nolint:exhaustruct_v5 // Tests supply only the fields used by the command.
func TestCheck(t *testing.T) {
	t.Parallel()

	rule := lint.Rule{
		Name: ruleName, Level: lint.Error, Check: lint.SchemaCheck{},
		Summary: "summary", Why: "reason", Fix: pageFix,
	}
	unreadable, link := rule, rule
	unreadable.Name = "page.unreadable"
	link.Name, link.Fix = "link.broken", "Point the link to an existing page."

	rules, err := lint.NewSet(rule, unreadable, link)
	if err != nil {
		t.Fatal(err)
	}

	now := &domain.Corpus{Pages: []*domain.Page{
		{Path: oldPage, Source: []byte("a\r\néx")},
		{Path: "new.md", Source: []byte("no location")},
	}}
	problem := lint.Problem{
		Page: oldPage, At: domain.Span{Start: 5, End: 6},
		Message: "bad\n\x1b" + strings.Repeat("é", 250), Allowed: []string{"yes", "no"},
		Related: []lint.Related{
			{Page: oldPage, At: domain.Span{Start: 3, End: 5}, Note: "see\x1b\r"},
			{Page: "other\x1b.md", Note: "check"},
		},
	}
	first := lint.Finding{Rule: ruleName, Level: lint.Error, Problem: problem}
	second := lint.Finding{
		Rule: ruleName, Level: lint.Advice,
		Page: "new.md", Message: "missing",
	}

	for _, format := range []string{cli.ModePlain, cli.ModeJSON} {
		t.Run(format, func(t *testing.T) {
			t.Parallel()

			run := runner{rules: rules, format: format, all: false}
			run.checkFindings(t, now, first, second)
			run.checkStatus(t, now, second)
			run.checkUnreadableAndRecordLink(t)
		})
	}
}

func noEnv(string) string { return "" }

type runner struct {
	rules  *lint.Set
	format string
	all    bool
}

func (r runner) checkFindings(t *testing.T, now *domain.Corpus, first, second lint.Finding) {
	t.Helper()

	out, status, diagnostic := r.execute(t, now, first, second)
	expect(t, out, oldPage, "new.md", ruleName, "Use one of: yes, no.", pageFix)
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

	if format == cli.ModeJSON {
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

func (r runner) checkStatus(t *testing.T, now *domain.Corpus, second lint.Finding) {
	t.Helper()

	advice, status, _ := r.execute(t, new(domain.Corpus), second)
	if status != 0 || !strings.Contains(advice, "advice") {
		t.Errorf("advice: %d %s", status, advice)
	}

	empty, status, _ := r.execute(t, now)
	if status != 0 || strings.Count(empty, "\n") != 1 {
		t.Errorf("empty report: %d %s", status, empty)
	}
}

func (r runner) execute(
	t *testing.T,
	now *domain.Corpus,
	findings ...lint.Finding,
) (string, int, string) {
	t.Helper()

	var out, stderr bytes.Buffer

	mode := cli.OutputMode{Format: r.format, Agent: false}
	load := func(
		_ context.Context, dir, tree string, pages []string,
		changed func(string) bool,
	) (lint.Report, *domain.Corpus, error) {
		if dir != "." || tree != "" ||
			!slices.Equal(pages, []string{oldPage}) || changed != nil {
			t.Errorf("unexpected load inputs: %s %s %v", dir, tree, pages)
		}

		return lint.Report{Pages: 396, Findings: findings}, now, nil
	}
	chooseMode := func() (cli.OutputMode, error) { return mode, nil }
	cmd := check.NewCmdCheck(check.Options{
		Stdout: &out, Getenv: noEnv, Mode: chooseMode, Load: load, Changed: nil, Rules: r.rules,
	})
	args := []string{oldPage}

	if r.all {
		args = append(args, "--all")
	}

	cmd.SetArgs(args)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	status := cli.Exit(cmd.ExecuteContext(t.Context()), &stderr, mode)

	return out.String(), status, stderr.String()
}

//nolint:exhaustruct_v5 // Tests supply only command fields.
func TestDirectoryOptions(t *testing.T) {
	t.Parallel()

	const rootFlag = "--root"

	for _, row := range []struct {
		args []string
		tree string
		code int
	}{
		{nil, "", 0},
		{[]string{rootFlag, "."}, ".", 0},
		{[]string{rootFlag, ""}, "", 1},
	} {
		var out, stderr bytes.Buffer

		called := false
		mode := cli.OutputMode{Format: cli.ModePlain}
		load := func(
			_ context.Context, dir, tree string, pages []string,
			_ func(string) bool,
		) (lint.Report, *domain.Corpus, error) {
			called = true

			if ([2]string{dir, tree}) != [2]string{".", row.tree} ||
				len(pages) != 0 {
				t.Errorf("unexpected load inputs: %s %s %v", dir, tree, pages)
			}

			return lint.Report{Pages: 1}, new(domain.Corpus), nil
		}
		cmd := check.NewCmdCheck(check.Options{
			Stdout: &out, Getenv: noEnv, Load: load, Rules: new(lint.Set),
			Mode: func() (cli.OutputMode, error) { return mode, nil },
		})
		cmd.SetArgs(row.args)
		cmd.SilenceErrors, cmd.SilenceUsage = true, true
		status := cli.Exit(cmd.ExecuteContext(t.Context()), &stderr, mode)

		if status != row.code || called != (row.code == 0) {
			t.Fatalf("%v: status %d, loaded %v", row.args, status, called)
		}

		if row.code != 0 && (out.Len() != 0 || !strings.Contains(stderr.String(), "usage")) {
			t.Fatalf("usage: %s %s", &out, &stderr)
		}
	}
}

//nolint:exhaustruct_v5 // Tests supply only report fields.
func (r runner) checkUnreadableAndRecordLink(t *testing.T) {
	t.Helper()

	const record = "docs/src/requirements/team/empty.yaml"

	now := &domain.Corpus{
		Pages: []*domain.Page{{Path: record}, {Path: oldPage, Source: []byte("link")}},
	}
	first := lint.Finding{
		Rule: "page.unreadable", Level: lint.Error, Page: record, Message: "Empty..",
	}
	second := lint.Finding{
		Rule:    "link.broken",
		Level:   lint.Error,
		Page:    oldPage,
		At:      domain.Span{Start: 0, End: 4},
		Message: "Missing document " + record + ".",
		Related: []lint.Related{{Page: record, Note: "Target path"}},
	}

	out, status, diagnostic := r.execute(t, now, first, second)
	if status != 1 {
		t.Fatalf("status %d: %s", status, diagnostic)
	}

	expect(t, diagnostic, "findings")

	if r.format == cli.ModeJSON {
		expect(
			t,
			out,
			`"line":1,"column":1,"page":"`+record+`","rule":"page.unreadable"`,
			`"message":"Empty.","fix":"Correct the page."`,
			`"page":"`+record+`","note":"Target path"`,
			`"line":1,"column":1,"page":"old.md","end":{"line":1,"column":5},"rule":"link.broken"`,
		)
	} else {
		expect(
			t,
			out,
			record+"\n  1:1 error page.unreadable: Empty. Correct the page.",
			"1:1 error link.broken: Missing document "+record+". Point the link to an existing page.",
		)
	}
}

//nolint:exhaustruct_v5 // The fixture has only the fields that a report uses.
func ruleSet(t *testing.T) *lint.Set {
	t.Helper()

	set, err := lint.NewSet(lint.Rule{
		Name: ruleName, Level: lint.Error, Check: lint.SchemaCheck{},
		Summary: "summary", Why: "reason", Fix: pageFix,
	})
	if err != nil {
		t.Fatal(err)
	}

	return set
}

//nolint:exhaustruct_v5 // The fixtures populate only report fields.
func TestReportLimit(t *testing.T) {
	t.Parallel()

	set := ruleSet(t)
	item := lint.Finding{
		Rule: ruleName, Level: lint.Error, Page: oldPage, Message: strings.Repeat("x", 180),
	}

	for _, format := range []string{cli.ModePlain, cli.ModeJSON} {
		t.Run(format, func(t *testing.T) {
			t.Parallel()

			limited := runner{rules: set, format: format, all: false}
			full := runner{rules: set, format: format, all: true}

			var findings []lint.Finding

			for {
				findings = append(findings, item)
				out, _, _ := full.execute(t, new(domain.Corpus), findings...)

				if len(out) > 8000 {
					findings = findings[:len(findings)-1]

					break
				}
			}

			near, _, _ := limited.execute(t, new(domain.Corpus), findings...)
			want, _, _ := full.execute(t, new(domain.Corpus), findings...)

			if near != want || len(near) < 7500 || len(near) > 8000 {
				t.Fatalf("near limit: %d bytes", len(near))
			}

			limited.checkLimit(t, full, slices.Repeat(findings, 4), false)

			huge := item
			huge.Allowed = slices.Repeat([]string{strings.Repeat("x", 200)}, 50)
			limited.checkLimit(t, full, []lint.Finding{huge, item}, true)
		})
	}
}

func (r runner) checkLimit(t *testing.T, full runner, findings []lint.Finding, none bool) {
	t.Helper()

	out, status, _ := r.execute(t, new(domain.Corpus), findings...)
	unlimited, fullStatus, _ := full.execute(t, new(domain.Corpus), findings...)

	if len(out) > 8000 || len(unlimited) <= 8000 || status != 1 || fullStatus != 1 {
		t.Fatalf("limited: %d bytes, status %d; full: %d bytes, status %d",
			len(out), status, len(unlimited), fullStatus)
	}

	expect(t, out, "--all")

	marker := "error page.check:"
	if r.format == cli.ModeJSON {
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

	if format == cli.ModeJSON {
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
