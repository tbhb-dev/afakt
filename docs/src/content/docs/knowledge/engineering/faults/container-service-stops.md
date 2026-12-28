---
type: Fault
title: A workload's container service stops
description: The program that starts each command in the guest ends, and no command can run after that.
x-afakt-id: 01mafncxjne5jaz9xkb7c5mjk4
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T08:31:00Z"
x-afakt-fault-step: exec
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/guest/runtime/process_linux_test.go#TestMainProcess"
    shows: stand-in
  - test: "internal/adapter/supervisor/guesttest/guest_test.go#TestMainProcess"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
x-afakt-code:
  - file: internal/guest/pid1/init_linux.go
    names: [daemon, serve]
  - file: internal/guest/runtime/container_linux.go
    names: [Connect, Ready]
  - file: internal/guest/runtime/process_linux.go
    names: [await]
  - file: internal/guest/runtime/tasks_linux.go
    names: [startExec, Signal]
  - file: internal/adapter/supervisor/guest.go
    names: [exited]
  - file: internal/adapter/outbound/vmprovider/serve.go
    names: [supervise]
---

# A workload's container service stops

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Fail | 4 | 2 | 8, critical | Reproduced | Stand in |

In the guest, a program called containerd starts each command. The guest starts containerd once, at boot. If it ends, nothing starts it again. If it hangs, nothing notices.

## Effect

If containerd goes away, the guest reports the main process as lost, because only containerd says when it ends. The supervisor then turns the virtual machine off, although all commands may still run. Severity is 4 because people lose that running work.

This workload can't start again. Unless `run --rm` has deleted it, its disk with `/workspace` stays, but like after a power cut, the newest writes can be missing, and files that a program was writing can be incomplete.

If containerd only hangs, the workload goes on. Nobody can start a command in it then. Commands that already run go on too, but afakt doesn't notice when they end.

## Cause

- **containerd crashes.** Reproduced at `c56d8790b` in a real guest on Linux, where a test ended containerd with `SIGKILL`. The supervisor reported the main process as lost, while the container and its command ran on.
- **The guest runs out of memory** and ends containerd to free some. The [memory limit of the container](guest-stops-answering.md#prevention) makes this unlikely, because the kernel then ends programs in the container. Even without that limit, at `34fcbfc18`, containerd still started commands after two tests had filled the memory of a real guest.
- **The helper process that containerd runs for the container ends.** The effect is the same. Reproduced at `a637f8b83` in a real virtual machine, where only that process ended.

Nobody has seen any of these happen by itself, so probability is 2, a guess. What this page says about a hang comes from reading the code.

## Prevention

The memory limit of the container keeps some memory free for containerd. A crash can still happen.

## Detection

An `exec` that runs ends with the reason `the guest lost track of the workload's main process`, and each later command says the same. After that, the workload is `lost`.

`run`, or an `exec` whose helper process ended, can instead say `the workload lost the command's exit status, and maybe some of its output: its system disk may be full, and the command may still be running`, although the disk isn't full. A later `exec` gives the real reason, unless `run --rm` has deleted the workload. This comes from reading the code.

If containerd hangs, new commands wait without a message, and `list` still shows the workload as `running`. The 60 seconds that `exec` gives a [silent guest](guest-stops-answering.md) don't help, because the guest itself still answers.

## Handling

### What afakt does

The supervisor turns the virtual machine off and keeps the disks, unless `run --rm` deletes them. It doesn't ask the guest to save them first, although the guest still could.

If containerd hangs, a command that it doesn't start has no time limit. After 16 of these, a signal has to wait too. A shutdown still gets through. Only the start of a workload has a limit: the supervisor gives up after 20 seconds, which for `run` covers the creation of the container and not the start of its command.

### What to do

You can't undo `delete`: it removes the workload's files, and ends commands that still run.

- **If the workload is `lost`,** [copy its files](main-process-ends-first.md#what-to-do) if you need them, then run `delete`.
- **If containerd hangs,** let the running commands finish first. Only their output shows when they're done, because `exec` doesn't return. Then copy the files and run `delete`. A copy that you make while the workload runs is like a disk after a power cut.

### Not built yet

In the plan, the guest [starts containerd again](../architecture/workloads/vm-init.md#restarts) after a crash, and the containers run on meanwhile. Whether containerd is ready is then part of the [health check](../architecture/workloads/vm-control-api.md#clock-and-health). A hang is different: containerd doesn't restart, and starting a command [has no time limit](../architecture/workloads/vm-control-api.md#cancel-and-time-limits) in the plan either.
