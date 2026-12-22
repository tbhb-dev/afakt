---
type: Fault
title: The Mac sleeps while workloads are running
description: Workloads stop during sleep, and their clocks may be behind afterward.
x-afakt-id: 01maff46vcezka9gqaq6qknx35
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:27:03Z"
x-afakt-fault-area: workloads
x-afakt-fault-step: run
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-disposition: ignore
x-afakt-fault-severity: 2
x-afakt-fault-occurrence: 4
x-afakt-fault-detection: 5
x-afakt-fault-evidence: assumed
x-afakt-fault-priority: high
x-afakt-tests: []
x-afakt-relations:
  can-cause: [guest-stops-answering.md]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/prepare_darwin.go
    names: [prepare]
---

# The Mac sleeps while workloads are running

| Area | Disposition | Priority | Severity | Occurrence | Detection | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Workloads | Ignore | High | 2 | 4 | 5 | Assumed | No |

When the Mac sleeps, its workloads stop too. afakt sets the guest's clock when the workload starts and never again.

## Effect

After the Mac wakes, the guest's clock may be behind. Files get the wrong time, which can confuse build tools. Severity is 2 while workloads have no network. It'll rise with network access, because encrypted connections need the right time.

## Cause

Closing a laptop, or leaving the Mac idle. Laptops do this daily, so occurrence is 4. Nobody has tested whether macOS corrects the guest's clock, or whether a workload still runs after the wake. The supervisor and the guest check on each other every 5 seconds. If one wakes well before the other, the supervisor could [turn the workload off](guest-stops-answering.md).

## Prevention

None.

## Detection

None.

## Handling

### What afakt does

Nothing.

### What to do

Run `date` in the workload if the time matters. If it's wrong, create a new workload.

### Not built yet

Nobody has decided how to correct the guest's clock.
