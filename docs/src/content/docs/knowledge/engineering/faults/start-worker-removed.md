---
type: Fault
title: Somebody removes a worker while its workloads run
description: A person removes a named worker from the server, and the machines of workloads from the server still run on it.
x-afakt-id: 01mb2vzen5fp6spbxpbrrfgya4
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T08:35:00Z"
x-afakt-fault-step: report
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: none
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/app/workerreport/stops_internal_test.go#TestUnknownStop"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
x-afakt-code:
  - file: internal/app/workerreport/starts.go
    names: [heed]
---

# Somebody removes a worker while its workloads run

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | None | 3 | 2 | 6, critical | Read in code | Stand in |

A person removes a named worker that has workloads from the server. Nobody can create such a workload yet.

## Effect

The server shows their starts as lost, and their machines keep running on the computer until their command ends or a limit of their time is over. Severity is 3 because a command goes on after the server has given it up.

## Cause

A person runs `afakt worker remove --force` for a worker that still has workloads. Probability is 2, a guess.

## Prevention

None.

## Detection

None. The server shows the starts of the removed worker as lost, while the supervisors on the computer still run.

## Handling

### What afakt does

It saves a new ID. A claimed start of the old ID that hadn't begun to boot doesn't boot. Running machines go on.

### What to do

1. Stop the worker's program. Its workloads end with it, and their files stay.
2. Start it again.

### Not built yet

afakt doesn't meet this yet: a removed worker has to destroy the machines from before and keep their disks, as the design of workload scheduling says.
