---
type: Fault
title: A create finishes after its cleanup
description: A create that the worker had given up on goes on, and starts a virtual machine that nobody expects.
x-afakt-id: 01mamyf7ehf1za0wkkkydvq72e
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T21:14:18Z"
x-afakt-fault-step: boot
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: not-cleaned-up
x-afakt-fault-response: stop
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/bootstrap/worker/boottest/create_property_test.go#TestLostHasNoMachine"
    shows: stand-in
  - test: "internal/bootstrap/worker/boottest/create_property_test.go#TestLateCreate"
    shows: stand-in
  - test: "internal/bootstrap/worker/boottest/create_property_test.go#TestLeftMachineHasReport"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
x-afakt-code:
  - file: internal/workflow/activities/create.go
    names: [CreateWorkload, withdraw, endLate, DestroyWorkload]
  - file: internal/workflow/workload.go
    names: [WorkloadCreate]
---

# A create finishes after its cleanup

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | Stop | 3 | 2 | 6, critical | Reproduced | Stand in |

Temporal gives up on a create that has been silent for 30 seconds, but it can't stop the code. The cleanup then looks for a virtual machine, doesn't find one, and records `lost`. If the create goes on after that, it starts one.

## Effect

Without the handling below, the virtual machine keeps its memory until the Mac restarts, and nothing looks for it again. Severity is 3, because a person has to find and end it. There's no work to lose, because nobody has used the workload yet.

## Cause

Something holds up a create right before it starts the virtual machine, such as a worker that's paused. Tests with a stand-in for the virtual machine and a real SQLite database reproduced the leftover at commit `857270600`, before the handling existed. How often a create stalls that way is a guess. No afakt program picks up such a job yet.

## Prevention

None. A check of the record before the start wouldn't help, because the cleanup can still come between the two.

## Detection

If afakt can't end the late virtual machine, the worker's log has an error with `fault` set to `create-finishes-late`, the workload's ID as `subject`, and the reason as `last_error`. The reason starts with `end the virtual machine`. If afakt can't read the workload, it starts with `read the workload`, and there may be no virtual machine. After a crash of the worker, nothing shows it.

## Handling

### What afakt does

A create that fails reads the workload's record again. If the workload is ending or has ended, the create ends its own virtual machine. Otherwise, it leaves the machine to the next try or to the cleanup. It never ends a machine that a newer try has taken over.

The virtual machine still stays in these cases:

- The worker crashes before it ends the machine.
- The worker can't read the database at that moment.
- Ending the machine fails, such as when [its supervisor hangs](supervisor-hangs.md).

### What to do

Find the `afakt-workload` process of the workload that's `lost`, and end it by hand. This stops its virtual machine.

### Not built yet

A worker that starts has to end the virtual machines of `lost` workloads, which would cover all three cases. Nobody has built that.
