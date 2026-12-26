// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/bootstrap/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
	"go.tbhb.dev/afakt/internal/domain/kblint/rules"
)

const (
	exampleGuide = `---
type: Guide
title: Example
description: An example.
x-afakt-id: ID
x-afakt-guide-status: draft
generated: {by: human:tony, at: "2026-12-24T10:00:00Z"}
---
`
	exampleFault = `---
type: Fault
title: Example
description: An example.
x-afakt-id: ID
x-afakt-fault-status: draft
generated: {by: human:tony, at: "2026-12-24T10:00:00Z"}
x-afakt-fault-step: run
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: fail
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: assumed
x-afakt-tests: []
x-afakt-code: [{file: a.go}]
x-afakt-relations: {handled-by: [../systems/example.yaml]}
---
# Example

| System |
| --- |

A condition.

## Effect
## Cause
## Prevention
## Detection
## Handling
### What afakt does
### What to do
### Not built yet
`
	exampleThreat = `---
type: Threat
title: Example (R1)
description: An example.
tags: [example]
status: draft
updated: "2026-12-24"
sidebar: {order: 1}
x-afakt-id: ID
x-afakt-label: R1
x-afakt-threat-severity: critical
x-afakt-threat-likelihood: unlikely
x-afakt-threat-risk: high
x-afakt-layers: [L4]
x-afakt-asi: [T11]
x-afakt-relations: {carried-out-by: [../actors/example.md]}
---
# Example (R1)

A summary.

## Attack
## Controls
## Residual
`
	sharedID    = "01maf7ecn2erj8sr8ez3xdmwka"
	draftStatus = "status: draft"
)

// ruleExamples has a page for each rule, with a change that the rule reports.
func ruleExamples() map[kblint.Name]struct{ page, from, to string } {
	return map[kblint.Name]struct{ page, from, to string }{
		"fault.wrong-criticality": {exampleFault, "criticality: 6", "criticality: 5"},
		"id.duplicate":            {exampleGuide, "ID", sharedID},
		brokenLink: {
			exampleGuide,
			"Z\"}\n---\n",
			"Z\"}\n---\n[Other](missing.md)\n",
		},
		"page.bad-outline":  {exampleFault, "A condition.\n", ""},
		"page.bad-value":    {exampleGuide, draftStatus, "status: finished"},
		"page.incomplete":   {exampleFault, "x-afakt-fault-step: run\n", ""},
		"page.missing-key":  {exampleGuide, "title: Example\n", ""},
		"page.unknown-key":  {exampleGuide, "title:", "titel: Example\ntitle:"},
		"page.unknown-type": {exampleGuide, "type: Guide", "type: Essay"},
		"path.missing":      {exampleFault, "file: a.go", "file: b.go"},
		"relation.loop": {
			exampleGuide,
			draftStatus,
			draftStatus + "\nx-afakt-relations: {superseded-by: [relation.loop.md]}",
		},
		unreadable:          {exampleGuide, "---\ntype", "type"},
		"relation.broken": {
			exampleGuide,
			"status: draft",
			draftStatus + "\nx-afakt-relations: {part-of: [missing.md]}",
		},
		"rule.invalid-citation": {exampleGuide, "\n---\n", "\n---\nSee `example-099`.\n"},
		"section.missing":       {exampleFault, "## Cause\n", ""},
		"threat.wrong-risk":     {exampleThreat, "risk: high", "risk: low"},
		"validation.wrong": {
			exampleGuide,
			"status: draft",
			"status: approved\nx-afakt-relations: {part-of: [first.md]}",
		},
	}
}

// repositorySchemas writes the real schemas, as a Bazel test tree has them.
func repositorySchemas(t *testing.T, root string) {
	t.Helper()

	const top = "../../../"

	files, err := filepath.Glob(top + "docs/cue/*.cue")
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range append(files, top+treeJSON) {
		data, err := os.ReadFile(name) //nolint:gosec // Reads the declared schemas.
		if err != nil {
			t.Fatal(err)
		}

		write(t, root, strings.TrimPrefix(name, top), string(data))
	}
}

// Each rule reports its example, and doesn't report the page without the change.
func TestEveryRuleHasExample(t *testing.T) {
	t.Parallel()

	root, examples, count := t.TempDir(), ruleExamples(), 0
	put := func(name, text string) {
		count++
		id := fmt.Sprintf("01maf7ecn2erj8sr8ez3xdmw%02d", count)
		write(t, root, docs+name+".md", strings.Replace(text, "ID", id, 1))
	}

	repositorySchemas(t, root)
	write(t, root, "a.go", "package a\n")
	write(t, root, docs+"first.md", strings.Replace(exampleGuide, "ID", sharedID, 1))

	for name, example := range examples {
		put(string(name), strings.Replace(example.page, example.from, example.to, 1))
		put("without/"+string(name), example.page)
	}

	report, _, err := kb.Load(t.Context(), root, root, false, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	found := make(map[string]bool)
	for _, finding := range report.Findings {
		found[finding.Page+" "+string(finding.Rule)] = true
	}

	set, err := kblint.NewSet(rules.All()...)
	if err != nil || set == nil {
		t.Fatal(err)

		return
	}

	for _, rule := range set.All() {
		page := string(rule.Name) + ".md " + string(rule.Name)
		if !found[docs+page] || found[docs+"without/"+page] {
			t.Errorf("%s needs an example that only its change makes wrong", rule.Name)
		}

		delete(examples, rule.Name)
	}

	if len(examples) > 0 {
		t.Errorf("examples of unknown rules: %v", examples)
	}
}
