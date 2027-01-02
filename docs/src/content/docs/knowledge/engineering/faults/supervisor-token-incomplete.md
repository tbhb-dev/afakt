---
type: Fault
title: A supervisor gets its token late or only in part
description: A managed workload fails to boot if its supervisor can't read the complete workload API document from the worker.
x-afakt-id: 01mb9ax3v9ectb3mm9wqvbnn25
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6.2-sol
  at: "2027-01-01T19:17:43Z"
x-afakt-fault-step: boot
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 1
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/modules/workloads/internal/handover/access_test.go#TestReceiveAccessNeverWaitsForGood"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
x-afakt-code:
  - file: internal/modules/workloads/internal/adapters/vmprovider/access.go
    names: [accessLimit, fromWorker]
  - file: internal/modules/workloads/internal/handover/access.go
    names: [ReceiveAccess]
---

# A supervisor gets its token late or only in part

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Fail | 2 | 1 | 2 | Reproduced | Stand in |

The worker gives the supervisor its token and connection settings in one document over a pipe.

## Effect

The supervisor exits before the virtual machine boots. The workload's command never starts.

## Cause

The worker may stop before it finishes writing the document, or it may take longer than the supervisor's ten-second read limit. The probability is an estimate.

## Prevention

For a planned worker stop, let workloads that are booting finish their boot first.

## Detection

If the read times out after ten seconds, the supervisor logs `the worker's document for the workload API didn't arrive in time`. If the pipe closes before the document is complete, the supervisor logs `the worker's document for the workload API isn't a valid one`. A running worker logs `instance not booted` when it sees the failure.

## Handling

### What afakt does

The supervisor closes its end of the pipe and exits. The worker records a failed boot when it sees the error.

### What to do

Check the worker and supervisor logs for the instance. If the worker stopped during the handoff, wait for it to come back before starting a new workload. If this keeps happening, keep both logs and check why the worker is stopping or stalling during startup.

### Not built yet

The distinction between a late document and an incomplete one is available only in the supervisor log.
