---
type: Fault
title: Somebody else's pull has the branch name of a build
description: The search for the pull of a build finds a pull from somebody else with the same branch name.
x-afakt-id: 01mb28e1h2e64849skfg6gehgc
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T01:18:32Z"
x-afakt-fault-step: open-pull
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-response: fail
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: internal/adapter/outbound/forge/github/pulls_internal_test.go#TestOwnPullOnly
    shows: stand-in
x-afakt-code:
  - file: internal/workflow/agent.go
  - file: internal/adapter/outbound/forge/github/pulls.go
    names: [OpenPull, find]
x-afakt-relations:
  handled-by: [../../../../../systems/work-service.yaml]
---

# Somebody else's pull has the branch name of a build

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Work service](../../../../../systems/work-service.yaml) | Fail | 3 | 2 | 6, critical | Read in code | Stand in |

A build looks for an open pull of its source branch before each try. It can [find one from somebody else](../architecture/work-management/workflows/build/faults.md#faults).

## Effect

A stranger's code could count as the agent's. Severity is 3, because a person has to look at that pull, and the work needs one more run.

## Cause

Somebody opens a pull from a fork, or from another account, with the same branch name.

The probability is a guess.

## Prevention

None.

## Detection

For another account's open pull of the same branches in the same repository, the error is `somebody else's open pull has these branches`. A pull from a fork doesn't stop the call, so nothing reports it.

## Handling

### What afakt does

The [forge port](../architecture/project-management/integration-service/calls.md) takes a pull only if the App's own bot account opened it, from, and into, the same repository. It doesn't open a second one beside another account's. afakt doesn't call the port yet.

### What to do

Nobody can reach this path today. With the error in hand, look at the open pull of the branch, and close it or use another branch.

### Not built yet

The plan has the build end as `failed`.
