---
type: Fault
title: A workload's guest stops answering
description: The supervisor turns the virtual machine off because its guest hangs or pauses.
x-afakt-id: 01mafncmq2ef8seskyc5aa5y1q
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T02:08:58Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: stop
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
  can-cause: [mac-disk-full.md]
x-afakt-code:
  - file: internal/guest/rpc/session.go
    names: [New, pingPeriod]
  - file: internal/adapter/outbound/vmprovider/vz_darwin.go
    names: [supervise]
---

# A workload's guest stops answering

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Stop | 4 | 2 | 8, critical | Reproduced | No |

A workload's supervisor keeps one connection to its guest and the session checks it every 5 seconds. A guest that has hung doesn't answer. Neither does one that's only paused and would recover.

## Effect

Everything running in the workload ends, and so does anything not yet written to its disk. The files usually stay. A supervisor that exits normally for `run --rm` deletes the files too. Severity is 4 because people lose running work.

## Cause

A bug in the guest's kernel can hang it until the next boot. A Mac that's short of memory could pause it for a while. Nobody has measured either, so probability is a guess.

Reproduced on a real virtual machine at `0c8548a6`. A pause of 15 seconds ended the workload without a new command connecting. A pause of 3 seconds ended it when a new command connected, and it survived 3 seconds without one. These runs preceded the increase in the host's stream-open limit from 1 to 5 seconds.

## Prevention

None.

## Detection

A connected command can end with `read length: EOF`. `run` returns 125 if its next call fails. This comes from reading the code. The next command reports the workload as `lost`, and so does `list`, but not why.

## Handling

### What afakt does

The supervisor turns the virtual machine off when the guest misses a check, or takes more than 5 seconds to accept a call. It doesn't wait to see if the guest recovers. The files usually stay, but `run --rm` can delete them.

### What to do

Create a new workload. Copy the old one's folder first if you need its files, then run `delete`.

### Not built yet

The plan is that a short pause doesn't end a workload, including when a new command tries to connect. The supervisor should log why it ends the workload.
