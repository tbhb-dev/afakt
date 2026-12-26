---
type: Fault
title: The commit for context assembly is unavailable
description: Git can't resolve the commit that context assembly needs.
x-afakt-id: 01mart3et4e4w9j7bf496txeh2
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6
  at: "2026-12-26T09:32:00Z"
x-afakt-fault-step: resolve-commit
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-response: fail
x-afakt-fault-severity: 1
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "test/e2e/af/af_test.go#TestAF"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/command-line-tool.yaml]
x-afakt-code:
  - file: internal/bootstrap/kb/assemble.go
    names: [Assemble]
  - file: internal/adapter/outbound/gitsnapshot/snapshot.go
    names: [ResolveCommit]
---

# The commit for context assembly is unavailable

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Command-line tool](../../../../../systems/command-line-tool.yaml) | Fail | 1 | 2 | 2 | Reproduced | Stand in |

The local clone can lack the commit a planner or reviewer asks `af kb assemble` to read.

## Effect

The person or agent waits for the commit before writing or checking the plan. Severity is 1 because the command gives an error before it produces a list.

## Cause

A shallow clone may lack an older commit, or a clone may lack a recent commit. The command test asks Git to resolve an unknown name in a temporary clone. Probability is 2, a guess.

## Prevention

Use the full commit hash and make sure the clone has that commit.

## Detection

The command exits with status 1. Its diagnostic includes `it may be missing from this clone; fetch the commit and retry`.

## Handling

### What afakt does

The command reports the unresolved commit and leaves standard output empty.

### What to do

Check the hash and fetch the commit into the local clone. Run the command again with the same starting points.

### Not built yet

Nothing.
