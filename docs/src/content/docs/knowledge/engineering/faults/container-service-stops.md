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
x-afakt-tests: []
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
---

# A workload's container service stops

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload](../../../../../systems/workload.yaml) | Fail | 3 | 2 | 6, critical | Assumed | No |

In the guest, a program called containerd starts each command. The guest starts containerd once, at boot. If it ends, nothing starts it again.

## Effect

Every new `exec` and `shell` fails until someone deletes the workload. An `exec` that was running returns 255 after about a second. Its command may still run. When the main process of `run` ends later, `run` returns 255 and not the real status. A new `run` needs the service during boot and signal delivery to a running main process needs it too. `/workspace` is intact, but commands can't read it. Severity is 3 because the workload needs repair, and there's no way in to repair it.

## Cause

A crash, or the guest running out of memory and ending containerd to free some. Nobody has seen or triggered either one, so probability is a guess. From reading the code, afakt doesn't restart it. The run cases also come from reading the code.

## Prevention

None.

## Detection

Each new command fails with an error from the guest, and `exec` and `shell` exit with status 1. A command that was already running gets status 255, without an error. The health check still passes, because it doesn't ask containerd.

## Handling

### What afakt does

The command fails, and afakt doesn't do more than that. `run` fails to start if containerd is unavailable during boot. If the service stops afterward, the signal call can fail and the wait ignores that error.

### What to do

Copy the workload's folder if you need its files, then run `delete`.

### Not built yet

Nobody has decided whether the guest should restart containerd, or whether the health check should cover it.

The commands still run [an older guest](../architecture/workloads/vm-images.md#in-the-first-iteration), and this page describes that one. The guest on `main` doesn't restart containerd either. When it can't get an exit status, it reports the status as lost, and not as 255. This comes from reading the code.
