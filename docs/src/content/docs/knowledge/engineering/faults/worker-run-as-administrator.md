---
type: Fault
title: Someone starts a worker with an administrator's rights
description: On Windows, a worker in an elevated shell refuses to start, so that nothing that it starts gets those rights.
x-afakt-id: 01mb55m9j8ek49t8y57fg0ar3e
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-31T04:30:00Z"
x-afakt-fault-step: listen
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "cmd/afakt-worker-next/main_test.go#TestElevatedRefused"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
x-afakt-code:
  - file: internal/platform/osdrivers/process/process.go
    names: [RefuseElevated]
  - file: cmd/afakt-worker-next/run.go
    names: [serve]
---

# Someone starts a worker with an administrator's rights

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

`afakt-worker-next` on Windows doesn't run with an elevated access token, because the processes that it starts for workloads would inherit the rights.

## Effect

The worker doesn't run. It stops before it makes its data folder or sends a report. Severity is 2, because a person has to start it another way.

## Cause

Someone starts it from a shell that they opened as administrator, or as a service of an account with those rights. Probability is 2, a guess. Reproduced with a stand-in for the token. Nobody has run the program in an elevated shell.

## Prevention

None.

## Detection

The worker exits with `doesn't run as an administrator`, what to do, and `this process has an administrator's rights`.

## Handling

### What afakt does

The worker exits with status 1. No variable or option turns the check off, also not `AFAKT_ALLOW_ELEVATED`.

### What to do

Start the worker from a shell that isn't elevated, with an account in the group Hyper-V Administrators.

### Not built yet

Nothing.
