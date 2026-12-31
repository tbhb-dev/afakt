---
type: Fault
title: A worker no longer has an instance that it claimed
description: The server ends the instance as lost and gives its room back, and output that hadn't arrived is missing.
x-afakt-id: 01mb1gxnzse96ryh8m45g1grcy
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T18:30:00Z"
x-afakt-fault-step: run
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 1
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/store/sqlite/store_test.go#TestStore"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/store/records/lost.go
    names: [lose, breakStream]
  - file: internal/adapter/outbound/store/records/report_starts.go
    names: [applyReport, openStarts, applyStart]
---

# A worker no longer has an instance that it claimed

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 4 | 1 | 4, critical | Reproduced | Stand in |

A worker has claimed an instance, and later its complete list of instances doesn't have it. No worker claims an instance yet.

## Effect

The server ends the instance as `lost`, unless it already has an outcome, which then stays. Either way, the room gets free, and output that hadn't arrived is `missing`. Nobody can tell from the instance whether the command ran, but its files are still on the worker if the worker has them. Severity is 4, because whatever ran in the workload can't report its result anymore.

`Lost` is the outcome of the instance. The workload has a [phase of its own](../architecture/workloads/instances.md#phases), and `main` doesn't move it on at the end of an instance yet.

## Cause

Something removed the worker's record of the workload, such as a person who deleted its folder, or a damaged disk. In the tests, a stand-in worker forgets an instance and reports without it. Probability is 1, a guess, because it takes something unusual.

## Prevention

The server only draws this conclusion from a report that says that its list is complete, that's the newest of the worker's current run, and that repeats a control number from the claim or later. A worker that's silent, or a report from before the claim, ends nothing.

## Detection

None, until someone reads the instance: it has the state `ended` and the outcome `lost`.

## Handling

### What afakt does

In the transaction that saves the report, the server ends the instance and marks its open output as missing.

### What to do

Look at the workload's folder on the worker's host before you delete anything, because the files can still be there.

### Not built yet

Nobody has decided how a person learns of a lost instance without reading it.
