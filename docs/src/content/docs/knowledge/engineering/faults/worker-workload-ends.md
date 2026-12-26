---
type: Fault
title: A worker's workload ends by itself
description: The virtual machine of a worker's workload ends, but its record still says that it's ready.
x-afakt-id: 01mafn09x3e70rm56pkqh2yyt5
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T04:03:00Z"
x-afakt-fault-step: run
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-response: none
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: read-in-code
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
  can-cause: [mac-disk-full.md]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/provider.go
    names: [reap, Running]
---

# A worker's workload ends by itself

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | None | 3 | 2 | 6, critical | Read in code | No |

No worker creates workloads yet. The plan in tbhb-dev/afakt#510 is that a worker records a new workload as `idle`. Its virtual machine can end after that, and the record stays the same.

## Effect

Anything that reads the record believes that the workload is ready. Severity is 3, because a person has to correct the record. Its disks also stay on the Mac.

## Cause

The supervisor [crashed](supervisor-crash.md), the guest closed its connection, or [the Mac restarted](mac-restarts.md). The code that starts virtual machines notices the end, but doesn't change a record. This comes from reading the code. How often it happens is a guess.

## Prevention

None.

## Detection

None. The record still says `idle`. Someone notices only that the workload no longer has an `afakt-workload` process.

## Handling

### What afakt does

Nothing. The disks stay, and so does the record.

### What to do

Match the folder to the workload with the `spec` file inside, and correct the record by hand. Check the folder for anything you need, then delete it.

### Not built yet

The plan is that the record changes to `lost` when the workload ends. Nobody has decided how to reach a lost workload's files, or when they're deleted.
