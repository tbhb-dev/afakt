---
type: Fault
title: A workload's guest stops answering
description: A workload's guest hangs or pauses, and its commands wait while the workload keeps running.
x-afakt-id: 01mafncmq2ef8seskyc5aa5y1q
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T06:45:00Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: none
x-afakt-fault-severity: 4
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 12
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/supervise_darwin_test.go#TestSupervisePausedGuest"
    shows: stand-in
  - test: "internal/guest/hostconn/hosttest/host_test.go#TestPause"
    shows: stand-in
  - test: "internal/adapter/inbound/guestconn/exec_test.go#TestExecNotOpened"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
  can-cause: [mac-disk-full.md]
x-afakt-code:
  - file: internal/guest/rpc/session.go
    names: [New, hostLimit]
  - file: internal/adapter/outbound/vmprovider/vz_darwin.go
    names: [supervise, watchSilence]
  - file: internal/guest/runtime/container_linux.go
    names: [containerSpec]
  - file: internal/adapter/inbound/guestconn/exec.go
    names: [openTimeout, expire]
---

# A workload's guest stops answering

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | None | 4 | 3 | 12, critical | Reproduced | Stand in |

A workload's supervisor keeps one connection to its guest. A guest that has hung doesn't answer. Neither does one that's only paused and would recover. If the connection itself ends, that's [another fault](guest-connection-breaks.md).

## Effect

Commands on the workload wait. When a paused guest recovers, it carries on without losing anything. A hung guest stays until someone deletes it, which loses its running work and anything not yet written to its disk. Meanwhile it keeps its memory. Severity is 4 because people lose running work.

## Cause

- **The programs in the workload need more memory than the guest has.** A workload has 6 GiB and no swap, and its container has no limit of its own. The guest's kernel then ends some programs. If a large number of small ones run, that isn't enough, and the guest is busy with nothing else.
- **A bug in the guest's kernel** can hang it until the next boot.
- **A Mac that's short of memory** could pause it for a while.

Agents run large builds and tests, so probability is 3, a guess that one runs out of memory from time to time. Nobody has measured the other two causes.

Tests at `34fcbfc18` reproduced the first cause with real workloads on a Mac:

| Programs in the workload | What happened |
| --- | --- |
| One that takes all the memory | The kernel ended it. `exec` returned 137, and another command ran on |
| 420 with 16 MiB each | The guest was silent for some seconds, then answered again. About 50 of the programs were gone, without a message |
| 700 with 8 MiB each | The guest didn't answer for more than 3 minutes, until the test deleted the workload. An `exec` in that time didn't print anything, and another command stopped |

Another test at the same commit reproduced a pause. It froze the process of a real virtual machine for 25 seconds. A command sent in that time waited, then succeeded, and the one that was running went on.

## Prevention

None. `create` and `run` have no option for a workload's memory.

## Detection

A command doesn't end, and doesn't print anything. `list` still shows the workload as `running`. The supervisor's log says `the guest doesn't answer: the workload keeps running`, and `the guest answers again` if it recovers. None of this names memory as the reason. A program that the kernel ended for its memory has status 137, the same as after any `SIGKILL`.

## Handling

### What afakt does

Nothing. The supervisor turns the virtual machine off only when someone asks, when the virtual machine ends by itself, when the guest closes its connection, or when [a command still runs after its `run` has ended](run-client-disconnects.md). As long as silence is the only problem, that machine stays on. If 16 new commands are already waiting for the guest, the next one fails after 10 seconds.

No command uses the [new kind of connection](guest-connection-breaks.md) yet. It waits too, but tests with stand-ins show two limits. One is 2 seconds for a health check. The other one is a minute for a guest that has started a command and has to open its streams. A caller then gets `guest didn't open the command's stream in time` and no output, although the command runs on.

### What to do

Wait for 5 minutes, or press Ctrl-C to leave the command. Only `delete` helps if the guest doesn't recover. That ends everything in the workload and removes its files, so copy its folder first if you need them, which you can find with `afakt workload view --local ID`.

If memory was the reason, start fewer programs at once in the next workload, such as with `make -j4`.

### Not built yet

The plan is that `exec` and `shell` wait for a limited time, then say that the workload is running and doesn't answer. It also has limits on CPU and memory for each container. Nobody has decided on their defaults, or how afakt should tell a person that memory ran out.
