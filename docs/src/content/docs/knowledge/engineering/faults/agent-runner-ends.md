---
type: Fault
title: The agent runner exits before it reports
description: The shell that watches a detached agent run exits before it can write a report.
x-afakt-id: 01mapvfj0xe2d8mgjytvex0de0
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-25T15:00:32Z"
x-afakt-fault-step: run
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: cannot-stop
x-afakt-fault-response: none
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: read-in-code
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/workload.yaml]
x-afakt-code:
  - file: internal/app/agentrun/run.sh
  - file: internal/app/agentrun/poll.sh
---

# The agent runner exits before it reports

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload](../../../../../systems/workload.yaml) | None | 3 | 2 | 6, critical | Read in code | No |

The script that runs the agent in a workload writes the report after the agent ends.

## Effect

An agent can keep running after it loses its time limit. The guest has no final report for the run.

## Cause

Something in the guest ends the runner before it writes the report. The agent has its own process group, so it can survive. This follows from how the scripts start the processes. How often it happens is unknown.

## Prevention

None.

## Detection

None from an afakt command. The poll script prints `gone` when it finds neither a report nor the runner's process.

## Handling

### What afakt does

The transcript stays in the workload. The poll script can still read it.

### What to do

Save any work you need from the workload before you delete it.

### Not built yet

No afakt command starts or recovers an agent run yet.
