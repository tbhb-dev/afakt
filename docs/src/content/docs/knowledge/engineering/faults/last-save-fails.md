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
  - file: internal/modules/workloads/internal/guest/runtime/stop_linux.go
    names: [StopContainers]
  - file: internal/modules/workloads/internal/adapters/vmprovider/serve.go
    names: [saveGuest, supervise]
---

# The guest can't save its disks at the end

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | None | 4 | 2 | 8, critical | Read in code | Stand in |

When the main process ends, the supervisor sends the guest a `shutdown`, which saves its disks. Then it stops the virtual machine. The save can fail, or take too long.

## Effect

The files stay, but what the workload wrote last can be missing. Linux can hold a write in memory for about 30 seconds before it reaches the disk, if the program doesn't call `fsync`. A file can also end in zeros. `list` doesn't show the failure. It has the workload as `exited`, with the status of the main process, and that can be 0. Severity is 4 because people can lose work.

## Cause

- **A process doesn't end.** The guest stops all processes, and gives up if one of them still runs a second after `SIGKILL`. That can happen while a process waits for a disk.
- **The disk for the workspace can't become read-only** within two seconds, or a write to it fails, such as on [a full Mac](mac-disk-full.md).
- **The guest doesn't answer** within 10 seconds, because it's [stuck](guest-stops-answering.md) or its computer is too busy.

These causes come from reading the code, and the probability is a guess.

## Prevention

The guest starts to write everything to its disks right after the request, while its processes still end. That leaves less for the end.

## Detection

The supervisor's log has a line with `the save isn't confirmed:` and the reason:

- `no answer from the guest: context deadline exceeded`, if the guest didn't answer in time.
- `"save_failed"` with the guest's own words, such as `killed processes still run`.

The log says `forcing the VM to stop` after that. Look for the first line, because the second can also follow a save that worked.

`afakt workload view --local ID` shows where the log is. After `run --rm`, nobody can see this, because the log goes with the workload.

## Handling

### What afakt does

The supervisor writes the line to its log and turns the virtual machine off. `run` returns the status of the main process, without a warning.

### What to do

Look for that line before you rely on files from a workload that has ended. If it's there, run the command again if you can. Otherwise, get the files out as after [any main process that has ended](main-process-ends-first.md#what-to-do), and compare them with what you expect.

For a result that you can't make again, let the command end with `sync`, or copy the files out while it still runs.

### Not built yet

Nobody has decided whether `run`, `list`, and `view` should say that the last save failed.
