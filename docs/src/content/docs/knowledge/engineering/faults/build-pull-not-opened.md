---
type: Fault
title: A build pushes, but can't open its pull
description: The push of a build succeeds, and the forge doesn't open the pull.
x-afakt-id: 01mb28e1gcer3r777y55b6a2a2
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T01:18:32Z"
x-afakt-fault-step: open-pull
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: internal/adapter/outbound/forge/github/pulls_internal_test.go#TestCallRefusals
    shows: stand-in
  - test: internal/adapter/outbound/forge/github/pulls_internal_test.go#TestOpenPullOnce
    shows: stand-in
x-afakt-code:
  - file: internal/workflow/agent.go
  - file: internal/adapter/outbound/forge/github/pulls.go
    names: [OpenPull, find]
x-afakt-relations:
  handled-by: [../../../../../systems/work-service.yaml]
---

# A build pushes, but can't open its pull

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Work service](../../../../../systems/work-service.yaml) | Fail | 2 | 2 | 4 | Read in code | Stand in |

A [build](../architecture/work-management/workflows/build/index.md) pushes its commit and then opens a pull. The second step can fail.

## Effect

The commit is on the forge without a pull, so nobody reviews it. Severity is 2, because work waits, without loss.

## Cause

The forge doesn't answer, or refuses the call. The App may lack the permission to write pull requests. Nobody has tried with a real App on a private repository whether that permission is enough.

The probability is a guess.

## Prevention

None.

## Detection

The [forge port](../architecture/project-management/integration-service/calls.md) returns one of these errors. People can't see these errors yet, because afakt doesn't call the port.

| What happened | Error |
| --- | --- |
| GitHub gave no usable answer | `the forge doesn't answer or failed` |
| GitHub refused the request | `the forge refused the request`, with GitHub's message beside it |
| The App may not do this | `the forge doesn't allow this to the App`, with GitHub's message beside it |
| GitHub doesn't show the App the repository | `the forge has no such repository or branch` |

## Handling

### What afakt does

The port looks for the pull again after any failure to open one, because GitHub [can lose the answer](../architecture/work-management/workflows/build/faults.md#faults) after it made the pull. It asks for a new pull once in each call. afakt doesn't call the port yet.

### What to do

Nothing yet, because nobody can reach this path.

### Not built yet

The plan has the [step](../architecture/work-management/workflows/build/activities.md) try for a limited time, and go on when the forge answers again. If somebody closes or merges the pull between a lost answer and the next call, the port doesn't find it, and asks for a new one.
