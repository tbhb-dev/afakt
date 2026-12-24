---
type: Fault
title: A workload's guest stops answering
description: A workload's guest hangs or pauses, and new commands fail after 60 seconds while the workload keeps running.
x-afakt-id: 01mafncmq2ef8seskyc5aa5y1q
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T06:45:00Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/supervise_darwin_test.go#TestSupervisePausedGuest"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/follow_test.go#TestAwait"
    shows: stand-in
  - test: "internal/bootstrap/localworkload/local_darwin_test.go#TestSilentWorkload"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
  can-cause: [mac-disk-full.md, command-input-cut.md]
x-afakt-code:
  - file: internal/guest/rpc/session.go
    names: [New, hostLimit]
  - file: internal/adapter/outbound/vmprovider/vz_darwin.go
    names: [supervise, watchSilence]
  - file: internal/adapter/outbound/vmprovider/guest.go
    names: [Await]
  - file: internal/bootstrap/localworkload/local_darwin.go
    names: [live, answerWait]
---

# A workload's guest stops answering

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Fail | 4 | 2 | 8, critical | Reproduced | Stand in |

A workload's supervisor keeps one connection to its guest. A guest that has hung doesn't answer. Neither does one that's only paused and would recover. If the connection itself ends, that's [another fault](guest-connection-breaks.md).

## Effect

Commands that already run wait, and new ones fail after 60 seconds. When a paused guest recovers, it carries on, and the output of its commands is complete. A pause of more than 5 seconds [can cut the input](command-input-cut.md) of an `exec -i`. A hung guest stays until someone deletes it, which loses its running work and anything not yet written to its disk. Meanwhile it keeps its memory. Severity is 4 because people lose running work.

## Cause

A bug in the guest's kernel can hang it until the next boot. A Mac that's short of memory could pause it for a while. Nobody has measured either, so probability is a guess.

Reproduced on a real virtual machine during work on tbhb-dev/afakt#564. The test froze the virtual machine's process for 30 seconds. A command sent in that time waited, then succeeded. At `00763aa28`, a pause of 12 to 15 seconds lost neither output nor an exit status, but cut the input of `exec -i`.

## Prevention

None.

## Detection

A new `exec` or `shell` prints nothing for 60 seconds. Then it says that the workload is running and doesn't answer. A command that already runs doesn't end, and doesn't print anything. `list` still shows the workload as `running`. The supervisor's log says `the guest doesn't answer: the workload keeps running`, and `the guest answers again` if it recovers.

## Handling

### What afakt does

`exec` and `shell` ask the guest for an answer before they start anything. Without one after 60 seconds, they fail with status 1 and leave the workload running. `run` keeps trying for as long as the supervisor runs.

The supervisor turns the virtual machine off only when someone asks, when the virtual machine ends, when the guest closes its connection, or when [a command still runs after its `run` has ended](run-client-disconnects.md). When silence is the only problem, the supervisor leaves the virtual machine on. If 16 new commands are already waiting for the guest, it drops the next one after 10 seconds, and that one asks again until its 60 seconds are over.

### What to do

Try again later, and press Ctrl-C if you want to leave an `exec` that's still waiting. An open `shell` passes Ctrl-C to the workload, so close its terminal window instead. A guest that doesn't recover needs `delete`, which removes the workload's files, so copy its folder first if you need them.

### Not built yet

A command that already runs when the guest stops answering waits without a limit and without a message. Nobody has decided what it should do.
