---
type: Fault
title: A workload ends while a command is using it
description: The running command ends too, and exec returns the same status as a command that failed.
x-afakt-id: 01mafncytpfndv6rhs0ryf1s8a
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T01:45:00Z"
x-afakt-fault-step: exec
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/follow_test.go#TestCommandGetsReason"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/follow_test.go#TestTaskFails"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/supervise_test.go#TestSuperviseEnds"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
x-afakt-code:
  - file: internal/cmd/afakt/workload/run/run.go
    names: [Run]
  - file: internal/adapter/outbound/vmprovider/run.go
    names: [Follow]
  - file: internal/cmdutil/exit.go
    names: [classify]
  - file: internal/adapter/outbound/vmprovider/guest.go
    names: [open, end]
  - file: internal/adapter/outbound/vmprovider/lost.go
    names: [Adopt, EndReason]
  - file: internal/adapter/outbound/vmprovider/provider.go
    names: [endReason, explain]
---

# A workload ends while a command is using it

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Fail | 4 | 2 | 8, critical | Reproduced | Stand in |

Someone deletes a workload while a command runs in it, or its virtual machine ends for another reason. The command ends with it, and its result is unknown.

## Effect

The command loses whatever it hadn't written to the disk yet. A `delete` removes the workload's files too. Severity is 4 because people lose running work.

A script can also act on a wrong answer. `exec` returns 1, and so do ordinary commands when they fail. In `exec ID -- grep -q done log`, 1 means that `grep` didn't find the text. It could also mean that the workload ended. `run` also loses the result, but returns 125 for an afakt error. A command can itself return 125.

## Cause

A `delete` ends the virtual machine, and so does a [crash](supervisor-crash.md), or a guest that [closes its connection](guest-connection-breaks.md). Reproduced with a stand-in guest, and at `00763aa28` with real workloads, for `exec` with `delete` and with a killed supervisor. The probability is a guess. The run path comes from reading the code.

## Prevention

None.

## Detection

Look at standard error. If the workload ended by itself, `exec` and `run` print why within about a second, such as `the workload ended: the VM failed: the guest's kernel may have crashed`. A later `exec` prints it too, unless `run --rm` has deleted the workload. `shell` prints the same messages as `exec`, and also returns 1.

After a `delete`, there's no reason to show. A killed supervisor can't write one either. While a command is starting, `exec` and `run` print `the command may have run in the workload, at least in part, so check what it did before you repeat it: the workload ended, and its log doesn't say why: workload stopped`. Once the command is already running, they print `the connection to the guest was lost, and the command may still be running`. In both cases, it isn't running anymore.

No error says whether the command finished. If only the main process ends, the workload stays, and [the status is 137](main-process-ends-first.md).

## Handling

### What afakt does

The supervisor writes the reason as the last line of its log. When a connection breaks, `exec` and `run` wait up to 1 second for the supervisor to end, and take the reason from the log. `exec` fails with status 1 and doesn't try again. `run` returns 125. Neither starts a new workload in place of the old one.

A shutdown that saves the disks sends `TERM` to the commands and waits up to 500 ms before it sends `KILL`. A `delete` gives them no time. The pinned VM image doesn't have this yet for a held container, one without a main process. Until afakt pins a newer image, such a shutdown can still cut commands short there.

If a process is still in its container a second after `KILL`, the guest doesn't confirm the save, because that process may still write. Its [answer](../architecture/workloads/vm-control-api.md#shutdown) is then `save_failed`, and the host ends the virtual machine anyway.

### What to do

Look at standard error before you trust a status of 1 from `exec` or 125 from `run`. Then run `afakt workload list --local`. If the workload is still there as `lost`, so are its files. `delete` removes them, and you can't undo that, so [copy what you need](main-process-ends-first.md#what-to-do) first. Check what the command did before you repeat it.

### Not built yet

The plan is that `exec` returns 125 instead of 1 when afakt fails or the workload ends. `run` already does. A command can return 125 too, so standard error still has to tell the two apart.
