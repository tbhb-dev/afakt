---
type: Fault
title: The run command loses its connection
description: The caller goes away, and the supervisor stops the main process of the new workload.
x-afakt-id: 01mahxmpx9fm6axfr3h86hqga4
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T01:18:00Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: stop
x-afakt-fault-severity: 4
x-afakt-fault-probability: 4
x-afakt-fault-criticality: 16
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/main_darwin_test.go#TestDisconnect"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/main_darwin_test.go#TestDisconnectBusyGuest"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/main_darwin_test.go#TestDisconnectBeforeStart"
    shows: stand-in
  - test: "internal/bootstrap/localworkload/local_darwin_test.go#TestWait"
    shows: stand-in
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/main_darwin.go
    names: [attach, abandon, insist, sender, release]
  - file: internal/adapter/outbound/vmprovider/vz_darwin.go
    names: [Serve]
  - file: internal/bootstrap/localworkload/local_darwin.go
    names: [Run, wait]
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
  can-cause: [create-interrupted.md, workload-left-running.md]
---

# The run command loses its connection

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Stop | 4 | 4 | 16, critical | Reproduced | Stand in |

The terminal closes, something kills the caller, or its output pipe closes during `run`. The supervisor sees the end of the caller's lifetime pipe.

## Effect

The supervisor stops a main process that has started. Someone loses running work, so severity is 4. With `--rm` the supervisor deletes the workload and its files. Without it, the supervisor keeps the files once the command has started, but the caller loses the remaining output and exit status.

## Cause

A connection to the terminal breaks or the caller crashes. A write to redirected output can also fail. People close terminals all the time, so probability is 4. It's the same for [a command from `exec`](client-disconnects.md). Stand-in tests close the lifetime pipe before and after the gate opens, and interrupt the wait twice. The real workload checks in the original run change also ended the caller during boot and execution. The code also shows how the supervisor removes the disks on disconnect.

## Prevention

The lifetime pipe and atomic gate prevent a main process from starting when the caller has already gone.

## Detection

The calling process is gone, so it can't give the command's exit status. If copying output fails and the caller is still running, `run` returns 125. A second interrupt returns status 2. In `list` and `view`, a kept workload is `exited`, or `lost` if the supervisor had to turn its virtual machine off. The supervisor's log then says `main process outlived its run command`.

## Handling

### What afakt does

Before the gate opens, the supervisor discards the workload. After it opens, the supervisor sends `SIGTERM`, then `SIGKILL` after 10 seconds if the command hasn't ended. A guest that already runs 16 calls refuses both. The supervisor tries each one again every second until the guest takes it. If the command still runs 40 seconds after the caller has ended, the supervisor turns the virtual machine off. It asks the guest to save its disks first, but a guest with 16 open calls refuses that too.

A workload without `--rm` then loses everything that runs in it, and what the guest hadn't written to its disks yet. `list` shows its exit status as `unknown`. The files stay, but afakt can't start the workload again.

With `--rm`, the supervisor also stops the virtual machine and removes the files. If the caller ends before the supervisor starts, [the partial folder can remain](create-interrupted.md).

### What to do

Check `list --local` before starting the work again. Preserve the folder of a kept workload if it contains results. For work that must continue after a disconnect, use `create` with a main command and keep the workload ID.

### Not built yet

The plan has a command to read retained output and attach to a running command. Nobody has decided how to recover an exit status after automatic deletion.
