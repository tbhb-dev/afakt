---
type: Fault
title: A page for context assembly is unavailable
description: A page in the chosen commit is unreadable, or a relation points to a missing page.
x-afakt-id: 01mart3et8eh69x0d7ax20r7yx
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6
  at: "2026-12-26T09:32:00Z"
x-afakt-fault-step: read-context
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-response: fail
x-afakt-fault-severity: 1
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/domain/kbquery/relation_test.go#TestAssemble"
    shows: stand-in
  - test: "test/e2e/af/af_test.go#TestAF"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/command-line-tool.yaml]
x-afakt-code:
  - file: internal/domain/kbquery/context.go
    names: [Assemble]
---

# A page for context assembly is unavailable

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Command-line tool](../../../../../systems/command-line-tool.yaml) | Fail | 1 | 2 | 2 | Reproduced | Stand in |

A malformed page or a broken relation can leave a gap in what a planner can assemble from a commit.

## Effect

The planner or reviewer has a partial list and may need to locate the missing material before continuing. Severity is 1 because the list shows the gap.

## Cause

The commit may contain invalid front matter or refer to a page that has moved. The command test commits a page with invalid YAML. The domain test creates a relation whose target is absent. Probability is 2, a guess.

## Prevention

Run [`af kb check`](../../../manual/reference/commands/af/af-kb-check.1.md) before committing a change to the knowledge base.

## Detection

Look for the page path followed by `could not be read` or `is missing` in the gaps.

## Handling

### What afakt does

The command reports the gaps and returns the pages it could assemble.

### What to do

Read the affected page or the source of the relation at the chosen commit. If the plan can use a newer commit, correct the page or its relation and assemble again from the corrected commit.

### Not built yet

Nothing.
