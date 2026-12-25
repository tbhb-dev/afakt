---
type: Fault
title: The Mac restarts while workloads are running
description: A restart ends every local workload. Their files stay, but afakt can't start them again.
x-afakt-id: 01mafwgamte8y97dvcsy9r4qfx
x-afakt-fault-status: draft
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
  - test: "internal/bootstrap/localworkload/local_darwin_test.go#TestLostWorkload"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
  can-cause: [mac-disk-full.md]
x-afakt-code:
  - file: internal/bootstrap/localworkload/local_darwin.go
    names: [find, lookup, Delete]
  - file: internal/adapter/outbound/vmprovider/lost.go
    names: [Lost, DiscardLost]
---

# The Mac restarts while workloads are running

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Fail | 4 | 3 | 12, critical | Read in code | Stand in |

A restart, a shutdown or a power loss ends every virtual machine on the Mac. After it, afakt reports each local workload as `lost` if its main process was still running. One whose main process had ended before stays `exited`, with its exit status, if the supervisor had saved it.

## Effect

Everything running in the workloads ends, and so does anything not yet written to a disk. The files stay. Severity is 4 because people lose running work.

## Cause

A system update, a power loss, or someone restarting the Mac. Every restart does this to every running workload. Probability is 3, a guess at how often a Mac in daily use restarts. Nobody has tried a real restart. If the restart interrupts `run --rm`, the cleanup may not finish. This comes from reading the code. A test with a stand-in folder shows that a lost workload refuses commands and keeps its files.

## Prevention

None. When macOS asks a supervisor to end, it turns the virtual machine off without letting the guest save first. That's read in the code.

## Detection

The restart is hard to miss. After it, `exec`, `shell`, and `list` report a workload that was running as `lost`. The error of `exec` and `shell` has `is lost: its supervisor is gone`.

## Handling

### What afakt does

It keeps each workload's files until someone runs `delete`. It can't start any of them again.

### What to do

Create new workloads. If you need work from an old one, copy its folder before you run `delete`. `afakt workload view --local ID` shows the folder. The work is in its file `work`, a Linux disk image that macOS can't open by itself.

### Not built yet

Nobody has decided whether someone can start a `lost` workload again, or how to get its files through afakt. Nobody has decided whether the guest should save before the Mac shuts down either.
