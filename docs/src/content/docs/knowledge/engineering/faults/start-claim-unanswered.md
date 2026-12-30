---
type: Fault
title: The answer to a claim of a start is missing
description: A named worker claims a reserved start, and the server's answer doesn't arrive or doesn't reach the disk.
x-afakt-id: 01mb2vzemrefs93ptkqy92nttm
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T07:20:00Z"
x-afakt-fault-step: claim
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: retry
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/app/workerreport/claims_internal_test.go#TestClaimOrders"
    shows: stand-in
  - test: "internal/app/workerreport/claims_internal_test.go#TestLostClaimThenStop"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/disks_test.go#TestReceivedFullDisk"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
x-afakt-code:
  - file: internal/app/workerreport/runs.go
    names: [claim, prepare]
  - file: internal/adapter/outbound/vmprovider/intent.go
    names: [Intend, Received]
---

# The answer to a claim of a start is missing

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | Retry | 2 | 2 | 4 | Read in code | Stand in |

A named worker claims a reserved start of a [workload from the server](../../../manual/reference/commands/afakt/afakt-workload.1.md#workloads-from-the-server). The answer doesn't arrive, or the worker can't write it. Nobody can create such a workload yet.

## Effect

The server may count the start as claimed while nothing runs. It keeps its room meanwhile. Severity is 2 because work waits.

## Cause

A server that restarts, a broken link, or a full disk on the worker. Probability is 2, a guess.

## Prevention

The worker writes its intent into the workload's folder before it claims. It boots only after the answer is on the disk.

## Detection

The worker's log has `start not claimed`, with the start, and the error.

```text
start not claimed
```

## Handling

### What afakt does

It sends the same claim again, with a growing pause of up to a minute, also after a restart. The server gives the same receipt, with the same deadline. If somebody has stopped the start meanwhile, the answer says so, and nothing boots. A refusal of the claim is the server's last word, and the worker stores it.

### What to do

1. Look at the error in the log, and free space on the disk if it's full.
2. Leave the worker running. It sends the claim again by itself.

### Not built yet

Nothing.
