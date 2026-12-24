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
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 12
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/supervise_darwin_test.go#TestSupervisePausedGuest"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/follow_test.go#TestAwait"
    shows: stand-in
  - test: "internal/bootstrap/localworkload/local_darwin_test.go#TestSilentWorkload"
    shows: stand-in
  - test: "internal/bootstrap/worker/boottest/vz_darwin_test.go#TestFullMemory"
    shows: real-guest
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
  - file: internal/adapter/outbound/vmprovider/guest.go
    names: [Await]
  - file: internal/bootstrap/localworkload/local_darwin.go
    names: [live, answerWait]
  - file: internal/guest/runtime/container_linux.go
    names: [containerSpec]
  - file: internal/guest/runtime/memory_linux.go
    names: [guestMemory, memoryLimit]
  - file: internal/adapter/inbound/guestconn/exec.go
    names: [openTimeout, expire]
---

# A workload's guest stops answering

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Fail | 4 | 3 | 12, critical | Reproduced | Real guest, Stand in |

A workload's supervisor keeps one connection to its guest. A guest that has hung doesn't answer. Neither does one that's only paused and would recover. If the connection itself ends, that's [another fault](guest-connection-breaks.md).

## Effect

Commands that already run wait, and new ones fail after 60 seconds. When a paused guest recovers, it carries on without losing anything. A hung guest stays until someone deletes it, which loses its running work and anything not yet written to its disk. Meanwhile it keeps its memory. Severity is 4 because people lose running work.

## Cause

- **The programs in the workload need more memory than the guest has.** A workload has 6 GiB and no swap. Without a [limit for its container](#prevention), the guest's own programs run short too. The guest's kernel then ends some programs. If a large number of small ones run, that isn't enough, and the guest is busy with nothing else.
- **A bug in the guest's kernel** can hang it until the next boot.
- **A Mac that's short of memory** could pause it for a while.

Agents run large builds and tests, so probability is 3, a guess that one runs out of memory from time to time. It stays at 3 until afakt boots a VM image with the limit. Nobody has measured the other two causes.

Tests at `34fcbfc18`, without the limit, reproduced the first cause with real workloads on a Mac. A second test at `857270600`, which has the limit of 60 seconds, repeated the last row:

| Programs in the workload | What happened |
| --- | --- |
| One that takes all the memory | The kernel ended it. `exec` returned 137, and another command ran on |
| 420 with 16 MiB each | The guest was silent for some seconds, then answered again. About 50 of the programs were gone, without a message |
| 700 or 800 with 8 MiB each | For more than 3 minutes, the programs in the guest nearly stopped, until the test deleted the workload. A new `exec` failed after 61 seconds. The guest answered the question of the next one, and then that one waited for more than 2 minutes, until an interrupt |

Tests with the limit, in a VM image built from `c315abe06` with this change:

| Programs in the workload | What happened |
| --- | --- |
| One that takes all the memory | The kernel ended it after about a second. `exec` returned 137, and new commands ran in less than a second |
| 700 with 8 MiB each | The kernel ended 31 to 71 of them. While they started, a new command took up to 5 seconds, and at most 1 second later |
| 1,200 with 8 MiB each | While they started, some new commands took 15 to 34 seconds. Later ones took less than 1 second |
| 750 with 8 MiB each, each started again as soon as it ended | New commands took from 4 seconds to more than a minute, for as long as this went on |

A pause is easier to survive. Without the limit, at both commits, a test froze the process of a real virtual machine for 25 seconds. A command sent in that time waited, then succeeded, and the one that was running went on.

## Prevention

The container has a memory limit of 384 MiB less than the guest's total, about 5.4 of 6 GiB. All commands of a workload share it. At the limit, the kernel ends the largest program in the container, and the guest's own programs go on. Reading a large number of files ends nothing, because the kernel drops their copies in memory first.

`create` and `run` have no option for a workload's memory.

## Detection

A new `exec` or `shell` prints nothing for 60 seconds. Then it says that the workload is running and doesn't answer. A command that already runs doesn't end, and doesn't print anything. `list` still shows the workload as `running`. The supervisor's log says `the guest doesn't answer: the workload keeps running`, and `the guest answers again` if it recovers. None of this names memory as the reason.

**Status 137 is the sign that the kernel ended a program for its memory.** Any other `SIGKILL` has the same status, so first make sure that nobody stopped the program. Where the status shows depends on what the kernel ended:

- **If it's the command,** `exec` and `run` return 137, and print nothing about it.
- **If the command started the program,** as a build starts a compiler, look for `Killed` or 137 in the output. A shell prints `Killed`. The command can return any status.
- **If it's the workload's main process,** the workload takes no more commands. `list` and `view` show it as `exited` with exit code 137. Commands that were running return 137, and new ones fail with `its main process has ended with status 137`.
- **If it's a command that hasn't started yet,** it returns 137 or fails with `possibly OOM-killed`.

## Handling

### What afakt does

`exec` and `shell` ask the guest for an answer before they start anything. Without one after 60 seconds, they fail with status 1 and leave the workload running. If the guest answers and then hangs, they wait without a limit. `run` keeps trying for as long as the supervisor runs.

The supervisor turns the virtual machine off only when someone asks, when the virtual machine ends, when the guest closes its connection, or when [a command still runs after its `run` has ended](run-client-disconnects.md). When silence is the only problem, the supervisor leaves the virtual machine on. If 16 new commands are already waiting for the guest, it drops the next one after 10 seconds, and that one asks again until its 60 seconds are over.

No command uses the [new kind of connection](guest-connection-breaks.md) yet. It waits too, but tests with stand-ins show two limits. One is 2 seconds for a health check. The other one is a minute for a guest that has started a command and has to open its streams. A caller then gets `guest didn't open the command's stream in time` and no output, although the command runs on.

### What to do

Try again later, and press Ctrl-C if you want to leave a command that's still waiting. A guest that doesn't recover needs `delete`, which removes the workload's files, so copy its folder first if you need them. `afakt workload view --local ID` shows the folder.

After a 137, the workload and its files are still there. Run the command again with fewer programs at once, such as with `make -j4`.

If the main process had the 137, `exec` and `shell` can't reach the files anymore. Those in `/workspace` stay in the file `work` in the workload's folder until `delete`. It's a disk with ext4, a file system of Linux. Copy it before you delete the workload.

### Not built yet

A command that already runs when the guest stops answering waits without a limit and without a message, and so does a new one whose question the guest still answered. Nobody has decided what it should do.

The VM image that afakt boots today is from before the limit. The next one has it.

Nobody has decided how afakt should tell a person that memory ran out. The design has the reason `oom_killed` for it, and nothing reports that yet.
