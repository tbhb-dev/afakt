---
type: Fault
title: A workload's container service stops
description: The program that starts each command in the guest ends, and no command can run after that.
x-afakt-id: 01mafncxjne5jaz9xkb7c5mjk4
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T22:25:00Z"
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

Every new `exec` and `shell` fails until someone deletes the workload. An `exec` that was running returns 255 after about a second. Its command may still run. When the main process of `run` ends later, `run` returns 255 and not the real status. A new `run` needs the service during boot and signal delivery to a running main process needs it too. `/workspace` is intact, but commands can't read it. Severity is 3 because the workload needs repair, and there's no way in to repair it.

With the [new kind of connection](guest-connection-breaks.md), which no command uses yet, it's worse. The guest asks containerd when the main process ends, and reports that process as lost if containerd goes away. The supervisor then gives up on the workload, although all its commands may still run.

## Cause

A crash, or the guest running out of memory and ending containerd to free some. Nobody has seen either one, so probability is a guess. At `34fcbfc18`, two tests filled the memory of a real guest. The guest ended other programs, and containerd still started commands afterward. In two more tests, the guest [stopped answering](guest-stops-answering.md), so nobody knows what happened to containerd. From reading the code, afakt doesn't restart containerd. The run cases also come from reading the code. For the new connection, one test with a stand-in for containerd breaks the wait for the main process, and another one checks what the supervisor does with a lost process.

## Prevention

None.

## Detection

Each new command fails with an error from the guest, and `exec` and `shell` exit with status 1. A command that was already running gets status 255, without an error. The health check still passes, because it doesn't ask containerd. If containerd hangs, new commands wait without a message. The 60 seconds that `exec` gives a [silent guest](guest-stops-answering.md) don't help, because the guest itself still answers. This comes from reading the code.

With the new connection, the supervisor's reason is `the guest lost track of the workload's main process`.

## Handling

### What afakt does

The command fails, and afakt doesn't do more than that. `run` fails to start if containerd is unavailable during boot. If the service stops afterward, the signal call can fail and the wait ignores that error.

With the new connection, a command that containerd doesn't start has no time limit. After 16 of these, a signal has to wait too. A shutdown still gets through.

### What to do

Copy the workload's folder if you need its files, then run `delete`.

### Not built yet

The plan is that the guest [starts containerd again](../architecture/workloads/vm-init.md#restarts) after a crash, and that the containers run on meanwhile. The [health check](../architecture/workloads/vm-control-api.md#clock-and-health) then says whether containerd is ready. A containerd that hangs doesn't restart in the plan, but calls to it fail at their time limits.

Only the guest on `main` has the new connection, and it doesn't restart containerd either. In a test with a real virtual machine at `a637f8b83`, something killed containerd's helper process for the container, and not containerd itself. The running command got an error, the guest refused the next one with `container_not_running`, and the supervisor reported the main process as lost. It could still save the workspace. The commands still run [an older guest](../architecture/workloads/vm-images.md#in-the-first-iteration).
