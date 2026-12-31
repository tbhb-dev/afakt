---
type: Fault
title: The Mac restarts while workloads are running
description: A restart ends every local workload. Most keep their files, but afakt can't start them again.
x-afakt-id: 01mafwgamte8y97dvcsy9r4qfx
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T07:31:20Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 12
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/local/host_test.go#TestLostWorkload"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/lost_test.go#TestRunDiscardsAbandoned"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
  can-cause: [mac-disk-full.md]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/local/host.go
    names: [find, Delete]
  - file: internal/adapter/outbound/vmprovider/lost.go
    names: [Lost, DiscardLost, discardAbandoned]
  - file: internal/adapter/outbound/vmprovider/serve.go
    names: [Serve]
  - file: internal/adapter/outbound/vmprovider/main.go
    names: [attachClient, discardLocal]
---

# The Mac restarts while workloads are running

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Fail | 4 | 3 | 12, critical | Read in code | Stand in |

A restart, a shutdown or a power loss ends every virtual machine on the Mac. After it, afakt reports each local workload as `lost` if its main process was still running. One whose main process had ended before stays `exited`, with its exit status, if the supervisor had saved it.

## Effect

Everything running in the workloads ends, and so does anything not yet written to a disk. The files stay, except after `run --rm` or an agent launch. Severity is 4 because people lose running work.

## Cause

A system update, a power loss, or someone restarting the Mac. Every restart does this to every running workload. Probability is 3, a guess at how often a Mac in daily use restarts. Nobody has tried a real restart, so this comes from reading the code. Tests with stand-in folders show that a lost workload refuses commands and keeps its files, and that the next `run` deletes one from `run --rm`.

## Prevention

None. When macOS asks a supervisor to end, it turns the virtual machine off without letting the guest save first. That's read in the code.

## Detection

The restart is hard to miss. After it, `exec`, `shell`, and `list` report a workload that was running as `lost`. The error of `exec` and `shell` has `is lost: its supervisor is gone`.

## Handling

### What afakt does

It keeps a workload's files until someone runs `delete`. The exceptions are a workload from `run --rm` and one that a worker made for an agent launch. If macOS asks the supervisor of one of these to end, it deletes the files. After a power loss it can't, so the next `run` or agent launch on this Mac does.

afakt can't start any of these workloads again.

### What to do

1. If you need work from an old workload, copy its folder first. You can't undo `delete`, which removes the files. If the workload came from `run --rm` or an agent launch, the next `run` or agent launch on this Mac removes them too, so copy the folder before you start either one or a worker. `afakt workload view --local ID` shows the folder.
2. Read the copy [on a Linux computer](main-process-ends-first.md#what-to-do). `/workspace` is in the file `work`, a disk image that macOS can't open by itself.
3. Create new workloads.

### Not built yet

The plan has no command that copies files out of an ended workload. A [snapshot](../architecture/workloads/snapshots.md#taking-one) and a workload from it do that. After a crash, the snapshot waits for the next instance to save the disks. The plan also has the supervisor leave each file on the disk as last written when the computer shuts down. A lost instance [doesn't come back](../architecture/workloads/instances.md#crashes). A task continues by itself in a new one, but a [one-off workload](../architecture/workloads/instances.md#one-off-workloads) has only one.
