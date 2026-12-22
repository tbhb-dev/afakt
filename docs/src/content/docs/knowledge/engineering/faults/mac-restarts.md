---
type: Fault
title: The Mac restarts while workloads are running
description: A restart ends every local workload. Their files stay, but afakt can't start them again.
x-afakt-id: 01mafwgamte8y97dvcsy9r4qfx
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:27:02Z"
x-afakt-fault-area: workloads
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-disposition: fail
x-afakt-fault-severity: 5
x-afakt-fault-occurrence: 4
x-afakt-fault-detection: 2
x-afakt-fault-evidence: read-in-code
x-afakt-fault-priority: high
x-afakt-tests:
  - test: "internal/bootstrap/localworkload/local_darwin_test.go#TestLostWorkload"
    shows: stand-in
x-afakt-relations:
  can-cause: [mac-disk-full.md]
x-afakt-code:
  - file: internal/bootstrap/localworkload/local_darwin.go
    names: [find, lookup, Delete]
  - file: internal/adapter/outbound/vmprovider/lost_darwin.go
    names: [Lost, DiscardLost]
---

# The Mac restarts while workloads are running

| Area | Disposition | Priority | Severity | Occurrence | Detection | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Workloads | Fail | High | 5 | 4 | 2 | Read in code | Stand in |

A restart, a shutdown or a power loss ends every virtual machine on the Mac. After it, afakt reports each local workload as `lost`.

## Effect

Everything running in the workloads ends, and so does anything not yet written to a disk. The files stay. Severity is 5 because people lose running work.

## Cause

A system update, a power loss, or someone restarting the Mac. Every restart does this to every running workload. Occurrence is 4, a guess at how often a Mac in daily use restarts. Nobody has tried a real restart. A test with a stand-in folder shows that a lost workload refuses commands and keeps its files.

## Prevention

None. When macOS asks a supervisor to end, it turns the virtual machine off without letting the guest save first. That's read in the code.

## Detection

The restart is hard to miss. After it, `exec` and `shell` report the workload as `lost`.

## Handling

### What afakt does

It keeps each workload's files until someone runs `delete`. It can't start a lost workload.

### What to do

Create new workloads. If you need work from an old one, copy its folder before you run `delete`. The work is in `workspace.ext4`, a Linux disk image that macOS can't open by itself.

### Not built yet

Nobody has decided whether someone can start a `lost` workload again, or how to get its files through afakt. Nobody has decided whether the guest should save before the Mac shuts down either.
