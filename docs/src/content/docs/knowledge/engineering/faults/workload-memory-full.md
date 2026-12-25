---
type: Fault
title: A workload runs out of memory
description: The guest's kernel kills the largest program, and afakt returns 137 without a reason.
x-afakt-id: 01mamxm26gf4hr0ets4yb0xmnr
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T02:59:00Z"
x-afakt-fault-step: exec
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: none
x-afakt-fault-severity: 4
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 12
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/bootstrap/worker/boottest/vz_darwin_test.go#TestFullMemory"
    shows: real-guest
x-afakt-relations:
  handled-by: [../../../../../systems/workload.yaml]
  can-cause: [main-process-ends-first.md, container-service-stops.md]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/vz_darwin.go
    names: [machine, defaultMemory]
  - file: internal/guest/runtime/container_linux.go
    names: [containerSpec, runJob]
  - file: internal/guest/runtime/memory_linux.go
    names: [guestMemory, memoryLimit]
  - file: internal/guest/runtime/exec_linux.go
    names: [awaitCommand]
---

# A workload runs out of memory

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload](../../../../../systems/workload.yaml) | None | 4 | 3 | 12, critical | Reproduced | Real guest |

Every workload has 6 GiB of memory and no swap space. When its programs need more, the kernel in the guest kills one of them. That's a different limit from [the Mac's own memory](mac-memory-short.md).

On this page, the guest still answers afterward. If a large number of programs need the memory together, the guest itself can run short and [stop answering](guest-stops-answering.md). The same `make -j` can lead to either one.

## Effect

The kernel kills the largest program, and that can be the build or the agent that matters most. If that's the main process, [the whole workload ends with it](main-process-ends-first.md), and nobody can read its files through afakt anymore. Severity is 4 because people lose running work.

## Cause

A large build, a test run in parallel, or more than one command at once. No command has a limit of its own. They all share the limit of the container with its main process. That's 384 MiB below the memory of the guest, which needs the rest for its own programs. Today's VM image [doesn't have that limit yet](guest-stops-answering.md#not-built-yet), so programs can use up all the memory of the guest.

Reproduced at `00763aa28` with real workloads. A command from `exec` kept taking memory, and ended after two minutes with status 137. Another command went on, and so did the main process. When the main process of `run` did the same, `run` returned 137, and the workload was `exited`. Probability is 3, a guess, as for [a guest that stops answering](guest-stops-answering.md#cause), because the cause is the same.

## Prevention

None. There's no option for more memory. The limit of the container, once an image has it, only [keeps the guest answering](guest-stops-answering.md#prevention).

## Detection

Status 137, without an error from afakt. If a command started the program that the kernel killed, as a build starts a compiler, the command can return any status. Look for 137 or `Killed` in its output, because shells print that. A new command can be the largest program before it even runs. It then returns 137, or fails with `possibly OOM-killed`.

The same status means that [the main process ended](main-process-ends-first.md), or that someone killed the command. If the main process ended, `afakt workload view --local ID` shows the workload as `exited` with its status, such as 137, and the file `work` in the workload's folder keeps the files from `/workspace` until someone runs `delete`. The supervisor's log says nothing either. Some programs notice first and print `out of memory` themselves.

## Handling

### What afakt does

Nothing. The workload still takes commands if its main process still runs.

### What to do

After a status of 137, run `afakt workload view --local ID`. Is the workload still `running`? Then its main process didn't end, so suspect the memory. Run the command again with fewer parallel jobs, such as `make -j2`, and with nothing else beside it. `afakt workload exec --local ID -- free -m` shows how much memory is free.

For work that needs a lot of memory, start the workload without a main command, and run the work with `exec`. The files then stay within reach if the kernel kills it.

### Not built yet

The plan is that the guest reports `oom_killed` when it happens to a main process, and has a setting for the memory of a workload. Nobody has decided how `exec` should report it.
