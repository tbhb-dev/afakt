---
type: Fault
title: The guest ends its connection reports partway through a record
description: The report stream ends cleanly with only part of the last record.
x-afakt-id: 01mb3ngqqqftvbnhy9aeev7vbs
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6
  at: "2026-12-30T14:28:00Z"
x-afakt-fault-step: forward-request
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 1
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/httpapi/guest/connections_test.go#TestAHostileReportEndsTheSession"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
x-afakt-code:
  - file: internal/guestclient/body.go
    names: [ended, violate]
---

# The guest ends its connection reports partway through a record

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Fail | 2 | 1 | 2 | Read in code | Stand in |

The guest reports each program's network connection to the host.

## Effect

The incomplete report can't open a program's connection. The host closes the guest session and all its streams.

## Cause

The guest sends part of a connection report and ends the HTTP stream without a reset. The test sends a partial JSON record from a stand-in guest. The probability is a guess.

## Prevention

Each report ends with a newline. The host checks each complete report before using it.

## Detection

The host's guest client returns `the guest broke the protocol: the guest's data: "incomplete connection report"`.

## Handling

### What afakt does

The guest client rejects the incomplete report and closes the session. The connection needs a new guest boot.

### What to do

Start a new workload. If the fault repeats, report the guest image digest and the supervisor's error.

### Not built yet

The supervisor has yet to use this guest API.
