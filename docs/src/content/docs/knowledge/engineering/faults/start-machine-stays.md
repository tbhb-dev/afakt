---
type: Fault
title: The machine of a stopped start doesn't go away
description: A named worker stops a workload from the server, and its supervisor or virtual machine stays.
x-afakt-id: 01mb2vzemnfzcbj8ym8tsk7wcx
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T07:10:00Z"
x-afakt-fault-step: stop
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: recover
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/stop_test.go#TestStopOfStart"
    shows: stand-in
  - test: "internal/app/workerreport/stops_internal_test.go#TestStopOrders"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/managedstop.go
    names: [Stop, askGraceful, stopSlack]
  - file: internal/app/workerreport/starts.go
    names: [heed, halt]
---

# The machine of a stopped start doesn't go away

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | Recover | 3 | 2 | 6, critical | Read in code | Stand in |

A named worker stops a workload from the server, and the supervisor hangs or takes too long. Nothing on `main` can create such a workload through the server's API yet.

## Effect

The start keeps its claim and its room until the virtual machine has gone. Severity is 3 because other work waits, and the files stay.

## Cause

A supervisor that hangs, a guest that doesn't end its process, or a computer that's too busy. Probability is 2, a guess.

## Prevention

None.

## Detection

The worker's log has `virtual machine not stopped`, with the start and the error, or `virtual machine not proven gone`, with the folder.

```text
virtual machine not stopped
virtual machine not proven gone
```

## Handling

### What afakt does

A supervisor has one second to acknowledge a stop. One that does gets the whole grace period for the main process. Five seconds after that, the worker ends it by force. Without an acknowledgment, the worker doesn't wait. The virtual machine ends with its supervisor. A forced end that fails gets another try after a growing pause.

The worker writes a stop into the workload's folder before it acknowledges it. After a restart, it reads the stop there and acts on it.

### What to do

1. Find the supervisor's process in the file `process` of the workload's folder, and end it.
2. Leave the folder alone. Its disks can have the only copy of the work.

### Not built yet

Nobody has tried this with a real supervisor that hangs.
