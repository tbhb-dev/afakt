---
type: Fault
title: A workload's guest stops answering
description: The supervisor turns the virtual machine off because its guest hangs or pauses for a few seconds.
x-afakt-id: 01mafncmq2ef8seskyc5aa5y1q
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:27:02Z"
x-afakt-fault-area: workloads
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-disposition: stop
x-afakt-fault-severity: 5
x-afakt-fault-occurrence: 3
x-afakt-fault-detection: 3
x-afakt-fault-evidence: reproduced
x-afakt-fault-priority: high
x-afakt-tests: []
x-afakt-relations:
  can-cause: [mac-disk-full.md]
x-afakt-code:
  - file: internal/guest/rpc/session.go
    names: [New, pingPeriod]
  - file: internal/adapter/outbound/vmprovider/vz_darwin.go
    names: [supervise]
---

# A workload's guest stops answering

| Area | Disposition | Priority | Severity | Occurrence | Detection | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Workloads | Stop | High | 5 | 3 | 3 | Reproduced | No |

A workload's supervisor keeps one connection to its guest and checks it every 5 seconds. A guest that has hung doesn't answer. Neither does one that's only paused and would recover.

## Effect

Everything running in the workload ends, and so does anything not yet written to its disk. The files stay. Severity is 5 because people lose running work.

## Cause

A bug in the guest's kernel can hang it until the next boot. A Mac that's short of memory could pause it for a while. Nobody has measured either, so occurrence is a guess.

Reproduced on a real virtual machine by freezing its process: a pause of 15 seconds ended it with no command running. That was an earlier build. The check that ended it hasn't changed since. The limit for accepting a call was 1 second then and is 5 seconds now, and nobody has tested the new one.

## Prevention

None.

## Detection

A connected command ends with `read length: EOF`. The next command reports the workload as `lost`, but not why.

## Handling

### What afakt does

The supervisor turns the virtual machine off when the guest misses a check, or takes more than 5 seconds to accept a call. It doesn't wait to see if the guest recovers. The files stay.

### What to do

Create a new workload. Copy the old one's folder first if you need its files, then run `delete`.

### Not built yet

The plan is that a short pause doesn't end a workload. Nobody has decided how long it should wait.
