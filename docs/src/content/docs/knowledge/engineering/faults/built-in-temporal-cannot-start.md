---
type: Fault
title: The built-in Temporal can't start
description: Temporal can't open its ports or files, and takes the whole server down with it.
x-afakt-id: 01mafp270gf9yv47g5187e02yz
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T07:31:20Z"
x-afakt-fault-step: start-temporal
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: panic
x-afakt-fault-severity: 2
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/temporalserver/server.go
    names: [Start]
  - file: internal/adapter/outbound/temporalserver/running.go
    names: [Open]
---

# The built-in Temporal can't start

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Panic | 2 | 3 | 6, critical | Reproduced | No |

Without another Temporal service in its settings, the server starts one inside its own process. That can fail.

## Effect

The server doesn't start. Severity is 2.

## Cause

The built-in Temporal needs about ten free ports and at least 25 open files. Another program can take a port right before Temporal opens it. A slow computer can also run past the time limit. Reproduced by allowing the process only 24 open files. With 30 at `579dec05`, the start hung, and Ctrl-C didn't end it. In about 75 ordinary starts on a Mac, one crashed, because Temporal couldn't connect to its own port, so probability is 3. The other causes come from reading the code.

## Prevention

The system seldom gives out the same free port twice in a row.

## Detection

The process ends with status 2 and about 30 lines of Go crash report. The first line has a reason, such as `failed to start service worker: context deadline exceeded` or `error creating client: failed reaching server`, but it doesn't mention Temporal.

## Handling

### What afakt does

The whole server crashes. It doesn't try again.

### What to do

Start the server again. If the start hangs, end the process with `kill -9` first. If it still fails, raise the limit on open files.

### Not built yet

Nobody has decided whether the server should try again, or stop with an error that names Temporal.
