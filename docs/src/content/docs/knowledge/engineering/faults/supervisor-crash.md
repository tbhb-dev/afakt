---
type: Fault
title: A workload's supervisor crashes
description: The process that runs a local workload's virtual machine ends, and the virtual machine ends with it.
x-afakt-id: 01maff46v6f0pv5as0hqastga2
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:27:02Z"
x-afakt-fault-area: workloads
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-disposition: fail
x-afakt-fault-severity: 5
x-afakt-fault-occurrence: 3
x-afakt-fault-detection: 3
x-afakt-fault-evidence: assumed
x-afakt-fault-priority: high
x-afakt-tests:
  - test: "internal/bootstrap/localworkload/local_darwin_test.go#TestLostWorkload"
    shows: stand-in
x-afakt-relations:
  can-cause: [mac-disk-full.md]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/vz_darwin.go
    names: [Serve, supervise]
  - file: internal/adapter/outbound/vmprovider/lost_darwin.go
    names: [Lost, DiscardLost]
---

# A workload's supervisor crashes

| Area | Disposition | Priority | Severity | Occurrence | Detection | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Workloads | Fail | High | 5 | 3 | 3 | Assumed | Stand in |

Each workload has one supervisor process, which runs its virtual machine. If the supervisor crashes or something kills it, the virtual machine ends at once.

## Effect

Everything running in the workload ends, and so does anything not yet written to its disk. The files stay. Severity is 5 because people lose running work.

## Cause

A bug in the supervisor or the hypervisor library, or macOS ending the process. Nobody has seen one, so occurrence is a guess.

## Prevention

None.

## Detection

afakt doesn't report it when it happens. The next command for that workload reports it as `lost`.

## Handling

### What afakt does

`exec` and `shell` refuse the workload and name the `delete` command. afakt keeps the files, and only `delete` removes them.

### What to do

Before you run `delete`, copy the workload's folder if you need anything from it. The work is in `workspace.ext4`, a Linux disk image. macOS can't open it by itself, so use a Linux computer.

### Not built yet

Nobody has decided how to reach the files of a lost workload through afakt, or whether the error should say that they're still there.
