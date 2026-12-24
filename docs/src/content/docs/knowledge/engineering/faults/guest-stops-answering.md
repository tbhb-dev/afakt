---
type: Fault
title: A workload's guest stops answering
description: A workload's guest hangs or pauses, and its commands wait while the workload keeps running.
x-afakt-id: 01mafncmq2ef8seskyc5aa5y1q
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:58:53Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: none
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/supervise_darwin_test.go#TestSupervisePausedGuest"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
  can-cause: [mac-disk-full.md]
x-afakt-code:
  - file: internal/guest/rpc/session.go
    names: [New, pingPeriod]
  - file: internal/adapter/outbound/vmprovider/vz_darwin.go
    names: [supervise, watchSilence]
---

# A workload's guest stops answering

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | None | 4 | 2 | 8, critical | Reproduced | Stand in |

A workload's supervisor keeps one connection to its guest. A guest that has hung doesn't answer. Neither does one that's only paused and would recover.

## Effect

Commands on the workload wait. When a paused guest recovers, it carries on without losing anything. A hung guest stays until someone deletes it, which loses its running work and anything not yet written to its disk. Meanwhile it keeps its memory. Severity is 4 because people lose running work.

## Cause

A bug in the guest's kernel can hang it until the next boot. A Mac that's short of memory could pause it for a while. Nobody has measured either, so probability is a guess.

Reproduced on a real virtual machine during work on tbhb-dev/afakt#564. A command sent while the virtual machine's process was frozen for 30 seconds waited, then succeeded.

## Prevention

None.

## Detection

A command doesn't end, and doesn't print anything. `list` still shows the workload as `running`. The supervisor's log says `the guest doesn't answer: the workload keeps running`, and `the guest answers again` if it recovers.

## Handling

### What afakt does

Nothing. The supervisor turns the virtual machine off only when someone asks, when the virtual machine ends, or when the guest closes its connection. When silence is the only problem, the supervisor leaves the virtual machine on. If 16 new commands are already waiting for the guest, the next one fails after 10 seconds.

The guest still checks on its supervisor, so a supervisor that alone pauses for about 10 seconds or more still loses its workload, because the guest closes its connection.

### What to do

Wait, or press Ctrl-C to leave the command. If the guest doesn't recover, run `delete`. It removes the workload's files, so copy its folder first if you need them.

### Not built yet

The plan is that `exec` and `shell` wait for a limited time, then say that the workload is running and doesn't answer. The guest is to stop checking on its supervisor.
