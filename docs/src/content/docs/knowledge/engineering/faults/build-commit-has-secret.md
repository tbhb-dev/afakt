---
type: Fault
title: A commit of a build contains a secret
description: A commit or a report of a build contains a secret, which the check before the push has to stop.
x-afakt-id: 01mb28e1freexvvyqd4cv27b1c
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T01:18:32Z"
x-afakt-fault-step: check-commits
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: exposed
x-afakt-fault-response: none
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: assumed
x-afakt-tests: []
x-afakt-code:
  - file: internal/workflow/agent.go
x-afakt-relations:
  handled-by: [../../../../../systems/work-service.yaml]
---

# A commit of a build contains a secret

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Work service](../../../../../systems/work-service.yaml) | None | 4 | 2 | 8, critical | Assumed | No |

An agent commits a secret, or writes one into its report. The [checks before the push](../architecture/work-management/workflows/build/maker.md#before-the-push) look for it.

## Effect

If the secret goes out with the push, it gets out. Severity is 4 for that reason.

## Cause

The agent copies a value from a file or from the output of a command into its work. A commit that removes it again doesn't take it out of the history.

The probability is a guess.

## Prevention

None.

## Detection

None, because nothing can report it yet.

## Handling

### What afakt does

Nothing yet, because this part isn't built.

### What to do

Nothing yet, because nobody can reach this path.

### Not built yet

The plan has the check read each commit since the start commit, push nothing, and send a message to a person with the name of the file and the kind of secret.
