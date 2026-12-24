---
type: Fault
title: The Mac sleeps while workloads are running
description: Workloads stop during sleep, and their clocks may be behind afterward.
x-afakt-id: 01maff46vcezka9gqaq6qknx35
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T02:08:58Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-response: none
x-afakt-fault-severity: 1
x-afakt-fault-probability: 4
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: assumed
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
  can-cause: [guest-stops-answering.md]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/prepare_darwin.go
    names: [prepare]
---

# The Mac sleeps while workloads are running

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | None | 1 | 4 | 4 | Assumed | No |

When the Mac sleeps, its workloads stop too. afakt sets the guest's clock when the workload starts and never again.

## Effect

After the Mac wakes, the guest's clock may be behind. Files get the wrong time, which can confuse build tools. Severity is 1 while workloads have no network. It'll rise with network access, because encrypted connections need the right time.

## Cause

Closing a laptop, or leaving the Mac idle. Laptops do this daily, so probability is 4. The pause can also break the output stream of a waiting `run`. This comes from reading the code. Nobody has tested whether macOS corrects the guest's clock, or whether a workload still runs after the wake. The supervisor and the guest check on each other every 5 seconds. If one wakes well before the other, the supervisor could [turn the workload off](guest-stops-answering.md).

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
