---
type: Fault
title: A workload runs out of memory
description: A command can return 137 when the workload runs out of memory.
x-afakt-id: 01mamxm26gf4hr0ets4yb0xmnr
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T08:31:00Z"
x-afakt-fault-step: exec
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 12
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/boottest/vz_darwin_test.go#TestFullMemory"
    shows: real-guest
  - test: "internal/app/workload/killed_internal_test.go#TestWhyKilledFallback"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
  can-cause: [main-process-ends-first.md, container-service-stops.md]
x-afakt-code:
  - file: internal/app/workload/killed.go
    names: [whyKilled, errMemory]
  - file: internal/adapter/outbound/vmprovider/serve.go
    names: [machine, defaultMemory]
  - file: internal/guest/runtime/container_linux.go
    names: [containerSpec]
  - file: internal/guest/runtime/memory_linux.go
    names: [guestMemory, memoryLimit]
  - file: internal/guest/runtime/process_linux.go
    names: [await]
---

# A workload runs out of memory

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Fail | 4 | 3 | 12, critical | Reproduced | Real guest, Stand in |

A workload has 6 GiB of memory and no swap space, unless `afakt-next` [asked for another size](#prevention), and with 6 GiB its programs can use about 5.4 GiB of that. When they need more, the kernel in the guest kills one of them. That's a different limit from [the Mac's own memory](mac-memory-short.md).

The guest still answers. It keeps the rest of the memory for its own programs, such as the one that starts each command. Only if hundreds of programs keep starting at the limit can answers take so long that the guest [seems to have stopped](guest-stops-answering.md).

## Effect

The kernel kills the largest program, and that can be the build or the agent that matters most. If that's the main process, [the whole workload ends with it](main-process-ends-first.md), and nobody can read its files through afakt anymore. Severity is 4 because people lose running work.

## Cause

A large build, a test run in parallel, or more than one command at once. No command has a limit of its own. They all share the limit of the container with its main process. That's 384 MiB below the memory of the guest, which needs the rest for its own programs.

Reproduced at `0b246bfdc` with a real workload. A command from `exec` took all the memory, and ended after 3 seconds with status 137. Another command went on, and so did the main process. New commands ran in less than 0.1 seconds. The [other page](guest-stops-answering.md#cause) has the rest of that test. At `00763aa28`, before the limit, the main process of `run` took all the memory. `run` returned 137, and the workload was `exited`.

Probability is 3, a guess, because agents run large builds and tests, and those run out of memory from time to time. [A guest that stops answering](guest-stops-answering.md#cause) has 2. That's a different event, because the guest goes on when the kernel ends a program at the limit.

## Prevention

`afakt-next workload create` and `run` have [`--memory SIZE`](../../../manual/reference/commands/afakt/afakt-next-workload-run.1.md#options), such as `--memory 12GiB`. The default is `6GiB`. The local commands of `afakt`, those with `--local`, have no option for more memory. The limit of the container only [keeps the guest answering](guest-stops-answering.md#prevention).

## Detection

The rest of this section is about the local commands of `afakt`. `afakt-next workload run` returns the main process's status, such as 137, and doesn't say why.

`exec` and `run` return 137 and say `if nobody killed the command, the workload may have run out of memory`. If a command started the program that the kernel killed, as a build starts a compiler, the command can return any status. Look for 137 or `Killed` in its output, because shells print that. A new command can be the largest program before it even runs. It then returns 137, or fails with `possibly OOM-killed`.

Ask the guest's kernel for the reason. If the workload is still `running`, `afakt workload exec --local ID -- dmesg` shows a line such as `Memory cgroup out of memory: Killed process 818 (awk)`. Look soon, because the kernel drops its oldest lines. This worked at `0b246bfdc` in the default image.

The same status means that [the main process ended](main-process-ends-first.md), or that someone killed the command. If the main process ended, `afakt workload view --local ID` shows the workload as `exited` with its status, such as 137, and the file `work` in the workload's folder keeps the files from `/workspace` until someone runs `delete`. The supervisor's log says nothing either. Some programs notice first and print `out of memory` themselves.

## Handling

### What afakt does

`exec` reports possible memory exhaustion if it can't read the main process's exit record within one second. `run` reports the same possibility when the main process returns 137. `TestWhyKilledFallback` covers missing and unreadable records, and `TestFullMemory` observes status 137 with a real guest. The workload still takes commands while its main process runs.

### What to do

With `afakt-next`, run the workload again with a larger `--memory`.

With `afakt`, check the kernel log. If it shows that the workload ran out of memory, retry with fewer parallel jobs, such as `make -j2`, and with nothing else running beside it. To see how much memory the workload has free, run `afakt workload exec --local ID -- free -m`.

For work that needs a lot of memory, start the workload without a main command, and run the work with `exec`. The files then stay within reach if the kernel kills it.

### Not built yet

The plan is that the guest reports `oom_killed` when it happens to a main process.
