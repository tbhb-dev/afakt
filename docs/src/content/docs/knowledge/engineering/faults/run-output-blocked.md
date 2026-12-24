---
type: Fault
title: The reader of a main process's output stalls
description: The program or file that receives main process output stalls.
x-afakt-id: 01mahxtjgxefxrdkh37p61dhmm
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T02:08:58Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: read-in-code
x-afakt-tests: []
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/output.go
    names: [readOutput]
  - file: internal/adapter/outbound/vmprovider/run_darwin.go
    names: [Follow]
  - file: internal/bootstrap/localworkload/local_darwin.go
    names: [wait]
x-afakt-relations:
  handled-by: [../../../../../systems/run-command.yaml]
  can-cause: [system-disk-full.md]
---

# The reader of a main process's output stalls

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Run command](../../../../../systems/run-command.yaml) | None | 2 | 2 | 4 | Read in code | No |

A destination for standard output or standard error of `run` stops accepting bytes, but keeps the connection open.

## Effect

The caller waits for its output write and can't report the command's result. Severity is 2 because someone must unblock the destination. The guest continues writing its log, which can [fill the system disk](system-disk-full.md).

## Cause

A slow pipe reader or a stalled output file. Probability is 2, a guess. Reading the code shows that the client writes each event before advancing its replay offset, and waits for the follower to finish.

## Prevention

None.

## Detection

The caller stops printing output and doesn't return, even if the main process has ended.

## Handling

### What afakt does

It waits without a time limit for the output write. The signal handler can still send a signal or stop waiting on a second interrupt.

### What to do

Let the output destination accept bytes again. If it won't, interrupt `run` twice. That also stops the command, and with `--rm` it deletes the workload and its files. Copy out what you need first. Then check the workload's state before you repeat the command.

### Not built yet

Nobody has decided how to detect a stalled output destination.
