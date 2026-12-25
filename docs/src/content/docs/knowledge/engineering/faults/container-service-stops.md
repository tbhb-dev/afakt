---
type: Fault
title: A workload's container service stops
description: The program that starts each command in the guest ends, and no command can run after that.
x-afakt-id: 01mafncxjne5jaz9xkb7c5mjk4
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T08:31:00Z"
x-afakt-fault-step: exec
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: assumed
x-afakt-tests:
  - test: "internal/guest/runtime/process_linux_test.go#TestMainProcess"
    shows: stand-in
  - test: "internal/adapter/supervisor/guesttest/guest_test.go#TestMainProcess"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload.yaml]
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
---

# A workload's container service stops

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload](../../../../../systems/workload.yaml) | Fail | 3 | 2 | 6, critical | Assumed | Stand in |

In the guest, a program called containerd starts each command. The guest starts containerd once, at boot. If it ends, nothing starts it again. If it hangs, nothing notices.

## Effect

The guest asks containerd when the main process ends, and reports that process as lost if containerd goes away. The supervisor then ends the workload, although all its commands may still run. `/workspace` is intact, but afakt can't start the workload again. Severity is 3 because someone has to create a new workload and repeat the work.

If containerd only hangs, the workload goes on. Nobody can start a command in it then.

## Cause

A crash, or the guest running out of memory and ending containerd to free some. Nobody has seen either one, so probability is a guess. The [memory limit of the container](guest-stops-answering.md#prevention) makes the second one unlikely, because the kernel then ends programs in the container. At `34fcbfc18`, before that limit, two tests filled the memory of a real guest. The guest ended other programs, and containerd still started commands afterward. In two more tests, the guest [stopped answering](guest-stops-answering.md), so nobody knows what happened to containerd. From reading the code, afakt doesn't restart containerd. One test with a stand-in for containerd breaks the wait for the main process, and another one checks what the supervisor does with a lost process.

## Prevention

The memory limit of the container keeps some memory free for containerd. A crash can still happen.

## Detection

Commands that run end with the reason `the guest lost track of the workload's main process`, and each later one says the same. The workload is `lost` then.

If containerd hangs, new commands wait without a message. The 60 seconds that `exec` gives a [silent guest](guest-stops-answering.md) don't help, because the guest itself still answers. This comes from reading the code.

## Handling

### What afakt does

The supervisor stops the virtual machine, and keeps the disks. It doesn't save them first.

A command that containerd doesn't start has no time limit. After 16 of these, a signal has to wait too. A shutdown still gets through.

### What to do

Copy the workload's folder if you need its files, then run `delete`.

### Not built yet

In the plan, the guest [starts containerd again](../architecture/workloads/vm-init.md#restarts) after a crash, and the containers run on meanwhile. Whether containerd is ready is then part of the [health check](../architecture/workloads/vm-control-api.md#clock-and-health). A hang is different: containerd doesn't restart. By default, the guest's methods `container.create`, `container.start`, `exec`, `attach`, and `signal` have no time limit, in the plan and in today's code. If one of them needs containerd, it waits until its caller gives up. When a workload starts, that's the supervisor, after 20 seconds.

In a test with a real virtual machine at `a637f8b83`, something killed containerd's helper process for the container, and not containerd itself. The running command got an error, the guest refused the next one with `container_not_running`, and the supervisor reported the main process as lost. The guest could still save the workspace, but the supervisor doesn't ask for that after such an end.
