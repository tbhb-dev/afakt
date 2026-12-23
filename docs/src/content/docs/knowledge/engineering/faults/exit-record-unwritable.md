---
type: Fault
title: The supervisor can't save the exit status
description: A file write or rename fails when the supervisor records the main process's exit.
x-afakt-id: 01mahxmpxaem19s4zer8yh8ymv
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-23T17:02:06Z"
x-afakt-fault-area: workloads
x-afakt-fault-step: run
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: read-in-code
x-afakt-tests: []
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/main_darwin.go
    names: [follow, recordExit]
  - file: internal/adapter/outbound/vmprovider/discover_darwin.go
    names: [Exited]
---

# The supervisor can't save the exit status

| Area | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| Workloads | None | 2 | 2 | 4 | Read in code | No |

The main process ends, but the supervisor can't write or rename its exit record.

## Effect

A kept workload can still appear to be running after its main process has ended. A script may wait for a state that never arrives. Severity is 2 because a person has to check the result.

## Cause

The folder is no longer writable, a disk write fails, or the Mac runs out of space. Probability is 2, a guess. Read in code. A stand-in test checks a successful exit record after a stream break, but no test makes the record write fail.

## Prevention

The supervisor writes a temporary file and renames it into place so that a reader doesn't see a partially written status.

## Detection

The supervisor logs `exit status not recorded` with the reason. `run` reads its own output stream and may still return the command's status. `list` and `view` don't learn about the failed write.

## Handling

### What afakt does

It logs the failure and stops following the main process. It doesn't retry the write.

### What to do

Keep the status from `run` if it arrived. Inspect the supervisor log and the workload with `view --local ID`. Correct the cause of any disk or permission error before starting another workload. Preserve any files you need before deleting the old one.

### Not built yet

Nobody has decided how to report an unknown exit status or retry writing it.
