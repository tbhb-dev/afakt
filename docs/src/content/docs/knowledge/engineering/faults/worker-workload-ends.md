---
type: Fault
title: A worker's workload ends by itself
description: The virtual machine of a worker's workload ends, but its record still says that it's ready.
x-afakt-id: 01mafn09x3e70rm56pkqh2yyt5
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T02:08:58Z"
x-afakt-fault-step: run
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-response: none
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
  can-cause: [mac-disk-full.md]
x-afakt-code:
  - file: internal/workflow/activities/create.go
    names: [CreateWorkload, boot]
  - file: internal/bootstrap/server/workload_darwin.go
    names: [configureWorkloads]
  - file: internal/adapter/outbound/vmprovider/provider_darwin.go
    names: [reap, Running]
---

# A worker's workload ends by itself

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | None | 3 | 2 | 6, critical | Reproduced | No |

Once a workload has started, the worker records it as `idle` and stops watching it. Its virtual machine can end later.

## Effect

Anything that reads the record believes that the workload is ready. Severity is 3, because a person has to correct the record. Its disks also stay on the Mac.

## Cause

The supervisor [crashed](supervisor-crash.md), the guest [stopped answering](guest-stops-answering.md), or [the Mac restarted](mac-restarts.md). Reproduced with a stand-in guest. How often it happens is a guess. No afakt command creates a worker's workload yet. Only a program that talks to Temporal directly can.

## Prevention

None.

## Detection

None until the server next starts. It then logs `workload not adopted: its disks are kept`, with the folder but not the workload's ID.

## Handling

### What afakt does

Nothing at first. At its next start, the server marks the folder so that it's never started again, and keeps the disks. It doesn't correct the record.

### What to do

Match the folder to the workload with the `spec` file inside, and correct the record by hand. Check the folder for anything you need, then delete it.

### Not built yet

The plan is that the record changes to `lost` when the workload ends. Nobody has decided how to reach a lost workload's files, or when they're deleted.
