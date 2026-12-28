---
type: Fault
title: The guest can't save its disks at the end
description: A workload ends, but its guest doesn't confirm that everything is on the disks, so the last writes can be missing.
x-afakt-id: 01may4pwqrfz8rzt0tjj509cyg
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T11:30:00Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: none
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/adapter/supervisor/guesttest/save_test.go#TestSave"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/supervise_test.go#TestSuperviseEnds"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
x-afakt-code:
  - file: internal/guest/pid1/init_linux.go
    names: [seal]
  - file: internal/guest/runtime/stop_linux.go
    names: [StopContainers]
  - file: internal/adapter/supervisor/save.go
    names: [Save]
  - file: internal/adapter/outbound/vmprovider/serve.go
    names: [saveGuest, supervise]
---

# The guest can't save its disks at the end

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | None | 4 | 2 | 8, critical | Read in code | Stand in |

When the main process ends, the supervisor asks the guest to save its disks, and then stops the virtual machine. The guest can fail to do that, or not answer in time.

## Effect

The files stay, but what the workload wrote last can be missing. Linux keeps writes in memory for up to about 30 seconds, unless the program asks for a sync, as databases and Git do for some files. A file can also end in zeros. `list` still shows the workload as `exited` with the status of its main process, even with status 0. Severity is 4 because people can lose work without a warning.

## Cause

- **A process survives.** The guest stops all processes, and gives up if one of them still runs a second after `SIGKILL`. A process that waits for a disk can do that.
- **The disk for the workspace can't become read-only** within two seconds, or a write to it fails, such as on [a full Mac](mac-disk-full.md).
- **The guest doesn't answer** within 10 seconds, because it's [stuck](guest-stops-answering.md) or its computer is too busy.

All of this comes from reading the code. The probability is a guess.

## Prevention

The guest starts to write everything to its disks as soon as it gets the request, while its processes still end. That leaves less for the end.

## Detection

Only the supervisor's log shows it, as `the save isn't confirmed:` and the reason. For a guest that doesn't answer, the reason is `no answer from the guest: context deadline exceeded`. If the guest reports the failure, the line has `"save_failed"` and what went wrong, such as `killed processes still run`. The next line is `forcing the VM to stop`. That one alone doesn't mean anything, because it also comes after a save that worked.

`afakt workload view --local ID` shows where the log is. After `run --rm`, nobody can see this, because the log goes with the workload.

## Handling

### What afakt does

The supervisor writes the line to its log and turns the virtual machine off. `run` returns the status of the main process, without a warning.

### What to do

Look for that line before you rely on files from a workload that has ended. If it's there, run the command again if you can. Otherwise, get the files out as after [any main process that has ended](main-process-ends-first.md#what-to-do), and compare them with what you expect.

To be sure of a result, let the command end with `sync`, or copy the files out while it still runs.

### Not built yet

Nobody has decided whether `run`, `list`, and `view` should say that the last save failed.
