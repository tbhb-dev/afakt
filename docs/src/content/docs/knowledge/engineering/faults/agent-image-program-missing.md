---
type: Fault
title: An agent image lacks a program
description: The script that starts an agent in a workload can't find a program it needs.
x-afakt-id: 01mapvfj0we3s9ngmta40bmxjj
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-25T15:00:32Z"
x-afakt-fault-step: run
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: read-in-code
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/workload.yaml]
x-afakt-code:
  - file: internal/app/agentrun/start.sh
---

# An agent image lacks a program

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload](../../../../../systems/workload.yaml) | Fail | 2 | 2 | 4 | Read in code | No |

The script that starts Claude Code needs Git and a program that can start a new process session.

## Effect

The agent run can't start. A person can try again with another image.

## Cause

The image has no `git`, `setsid`, or `claude` on its search path. The startup check shows this. How often it happens is unknown.

## Prevention

Use an image that has all three programs.

## Detection

The script prints `the image has no PROGRAM` and exits with status 127.

## Handling

### What afakt does

The script checks for those programs before it creates the run folder.

### What to do

Choose an image with the missing program.

### Not built yet

No afakt command starts the agent scripts yet.
