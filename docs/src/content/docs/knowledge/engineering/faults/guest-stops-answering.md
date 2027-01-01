---
type: Fault
title: A workload's guest stops answering
description: A workload's guest hangs or pauses. Its running commands wait without a message, and new ones fail after 60 seconds.
x-afakt-id: 01mafncmq2ef8seskyc5aa5y1q
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T08:31:00Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/await_internal_test.go#TestAwait"
    shows: stand-in
  - test: "internal/adapter/control/router_test.go#TestRouterErrors"
    shows: stand-in
  - test: "internal/adapter/supervisor/guesttest/commands_test.go#TestPausedGuest"
    shows: stand-in
  - test: "internal/adapter/outbound/terminaltool/shell_test.go#TestShellLeave"
    shows: stand-in
  - test: "internal/adapter/supervisor/guesttest/save_test.go#TestWatch"
    shows: stand-in
  - test: "internal/guest/hostconn/hosttest/host_test.go#TestPause"
    shows: stand-in
  - test: "internal/adapter/inbound/guestconn/exec_test.go#TestExecNotOpened"
    shows: stand-in
  - test: "internal/guest/hostconn/hosttest/cancel_linux_test.go#TestCancelExec"
    shows: stand-in
  - test: "internal/adapter/inbound/guestconn/cancel_test.go#TestCancelNotices"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
  can-cause: [last-save-fails.md]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/serve.go
    names: [supervise]
  - file: internal/adapter/supervisor/save.go
    names: [Watch]
  - file: internal/adapter/outbound/vmprovider/guest.go
    names: [Await, answers, fromSupervisor]
  - file: internal/adapter/outbound/vmprovider/local/host.go
    names: [Enter]
  - file: internal/adapter/inbound/guestconn/call.go
    names: [methods]
  - file: internal/adapter/control/router.go
    names: [toError]
  - file: internal/app/workload/shell.go
    names: [copyInput, killUnreachable]
  - file: internal/guest/runtime/container_linux.go
    names: [containerSpec]
  - file: internal/guest/runtime/memory_linux.go
    names: [guestMemory, memoryLimit]
  - file: internal/adapter/inbound/guestconn/exec.go
    names: [openTimeout, expire]
  - file: internal/guest/runtime/tasks_linux.go
    names: [Cancel]
  - file: internal/adapter/inbound/guestconn/control.go
    names: [write]
---

# A workload's guest stops answering

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Fail | 4 | 2 | 8, critical | Reproduced | Stand in |

A workload's supervisor keeps one connection to its guest. A guest that has hung doesn't answer. Neither does one that's only paused and would recover. If the connection itself ends, that's [another fault](guest-connection-breaks.md). If a workload runs out of memory, the kernel ends a program and the guest still answers, which is [a page of its own](workload-memory-full.md). It ends up here only if hundreds of programs keep starting then.

## Effect

Commands that already run wait. New ones wait for up to 60 seconds, and then they fail. When a paused guest recovers, it carries on, and the input and output of its commands are complete. New commands that still wait start then. A hung guest stays until someone deletes it, which loses its running work and anything not yet written to its disk. Meanwhile it keeps its memory. Severity is 4 because people lose running work.

## Cause

- **The programs in the workload need more memory than they can have.** A workload has 6 GiB and no swap. With the [limit for its container](#prevention), the guest's kernel ends some programs, and the guest answers late only if hundreds of them keep starting. Without the limit, the guest's own programs ran short too, and the guest was busy with nothing else.
- **A bug in the guest's kernel** can hang it until the next boot.
- **A Mac that's short of memory** could pause it for a while.

Agents run large builds and tests, so they [run out of memory](workload-memory-full.md#cause) from time to time. The VM image that afakt boots has the limit. With it, the guest answered in each test, even if late. Probability is 2, a guess, because a lack of memory alone didn't stop the guest in these tests, and nobody has measured the other two causes.

Tests at `34fcbfc18`, without the memory limit, reproduced the first cause with real workloads on a Mac. A second test at `857270600`, where `exec` already gave up on a silent guest after 60 seconds, repeated the last row:

| Programs in the workload | What happened |
| --- | --- |
| One that takes all the memory | The kernel ended it. `exec` returned 137, and another command ran on |
| 420 with 16 MiB each | The guest was silent for some seconds, then answered again. About 50 of the programs were gone, without a message |
| 700 or 800 with 8 MiB each | For more than 3 minutes, the programs in the guest nearly stopped, until the test deleted the workload. A new `exec` failed after 61 seconds. The guest answered the check of the next one, and then that one waited for more than 2 minutes, until an interrupt |

Tests with the limit. Those at `c315abe06` used a VM image built for the test. Those at `0b246bfdc` used the image that afakt boots, on a Mac where other virtual machines ran too, so their times may be a bit off:

| Programs in the workload | Commit | What happened |
| --- | --- | --- |
| One that takes all the memory | `c315abe06` | The kernel ended it after about a second. `exec` returned 137, and new commands ran in less than a second |
| One that takes all the memory | `0b246bfdc` | The kernel ended it after 3 seconds. `exec` returned 137, new commands took at most 0.07 seconds, and another command ran on |
| 700 with 8 MiB each, started one after another | `0b246bfdc` | The kernel ended 19 of them, with status 137, and the others ran on. A new command each second took at most 0.09 seconds |
| 700 with 8 MiB each | `c315abe06` | The kernel ended 31 to 71 of them. While they started, a new command took up to 5 seconds, and at most 1 second later |
| 1,200 with 8 MiB each | `c315abe06` | While they started, some new commands took 15 to 34 seconds. Later ones took less than 1 second |
| 750 with 8 MiB each, each started again as soon as it ended | `c315abe06` | New commands took from 4 seconds to more than a minute, for as long as this went on |

A pause is easier to survive. Without the limit, at both commits, a test froze the process of a real virtual machine for 25 seconds. A command sent in that time waited, then succeeded, and the one that was running went on. At `2d340b6f4`, a real workload got all 200 MB of an `exec -i` in spite of a pause of 15 seconds. When the test froze that process for a minute, macOS ended the virtual machine, and so the workload. A guest that hangs by itself doesn't have that problem.

## Prevention

The container has a memory limit of 384 MiB less than the guest's total, about 5.4 of 6 GiB. At `0b246bfdc`, the kernel of a real guest gave its limit as 5,692,428 of 6,085,644 kB. All commands of a workload share it. At the limit, the kernel ends the largest program in the container, and the guest's own programs go on. A test in a real guest covers that. Reading a large number of files ends nothing, because the kernel drops their copies in memory first.

`create` and `run` have no option for a workload's memory.

## Detection

A new `exec` or `shell` prints nothing for 60 seconds. Then it says `it's running and doesn't answer, so no command was started: try again later`, with the workload's ID in front. A command that already runs waits without a message, and `list` still shows the workload as `running`.

If the [supervisor hangs](supervisor-hangs.md), all that looks the same. Only for a silent guest does the [supervisor's log](../architecture/workloads/command-path.md#find-the-workload) say `the guest doesn't answer: the workload keeps running`, and `the guest answers again` if it recovers. The second line can come late, by about a quarter of the silence. None of this names memory as the reason.

A guest with the limit answers when memory runs out, and a program ends with status 137. [Another page](workload-memory-full.md) says how to recognize that.

## Handling

### What afakt does

`exec` and `shell` ask whether the guest answers before they start anything. If it's silent, the supervisor replies with a timeout error after 2 seconds, and they ask again. After 60 seconds they give up with status 1, and no command has started. If the guest stops answering right after that check, they have already sent the command, and it waits without a limit. That last part comes from reading the code. `run` waits for as long as the supervisor runs.

The supervisor turns the virtual machine off only when someone asks, when [the main process has ended](main-process-ends-first.md), when the virtual machine ends, when [the guest's connection breaks](guest-connection-breaks.md), or when [a command still runs after its `run` has ended](run-client-disconnects.md). When silence is the only problem, the supervisor leaves the virtual machine on. At most 64 commands can wait at once. One more fails right away and says so.

Canceling a sent `exec` before its answer arrives queues a notice. That call still occupies one of the supervisor's 16 slots until the supervisor writes the notice. New calls that need a slot wait if all 16 are in use. When the guest reads the notice, it skips the start or kills the command's process group. Background programs keep running if the command's first process has already ended. A pause right after startup leaves the guest a minute to open the command's streams. After that, `exec` fails with `the connection to the guest was lost, and the command may still be running`, and nobody gets the output.

In `TestCancelNotices`, the guest stopped reading until the stream window filled. All 16 notices arrived when the guest resumed reading.

Copying a repository with `create --repo` can stall while the guest starts the command or reads the bundle, or while afakt waits for the exit status. The [copy fails after five minutes](repository-copy-fails.md#handling), and `create` deletes the workload because a timeout doesn't end Git in the guest.

### What to do

Wait for a while, because a paused guest carries on by itself. If a command failed with `it's running and doesn't answer, so no command was started`, you can send it again.

Don't send a command a second time while the first one still waits, or both can run. To give up on it, press Ctrl-C. It ends an `exec` or a `shell` that's still waiting, but the command may have run, so check before you repeat it. An open `shell` passes Ctrl-C on to the workload, so press Ctrl-P and then Ctrl-Q instead. That leaves the shell within a second, and its programs may still run in the workload. A test with a stand-in shows that, and nobody has tried it with a real guest that hangs.

A guest that doesn't recover needs `delete`. That ends the workload's programs and removes its files, and you can't undo it. Copy its folder first if you need them. `afakt workload view --local ID` prints its path. The files are in the disk image `work`, which [macOS can't open by itself](main-process-ends-first.md#what-to-do). If the workload still runs while you copy it, the copy is like a disk after a power cut. Files that a program was writing can be incomplete, and the newest ones can be missing.

If memory was the reason, start fewer programs at once in the next workload, such as with `make -j2`.

### Not built yet

A command that already runs has no time limit in the plan either, because [silence doesn't end a session](../architecture/workloads/supervision.md#unresponsive-guest). Nobody has decided whether it should say that it's waiting.
