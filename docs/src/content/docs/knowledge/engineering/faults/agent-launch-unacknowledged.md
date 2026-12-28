---
type: Fault
title: Temporal doesn't acknowledge an agent launch
description: A failed start call leaves the workflow's start status unknown.
x-afakt-id: 01manzyzxge50s13y2zm8vt598
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6
  at: "2026-12-26T02:04:17Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/app/launch/launch_test.go#TestSubmit"
    shows: stand-in
  - test: "internal/adapter/inbound/httpapi/agent_test.go#TestLaunchSubmission"
    shows: stand-in
  - test: "internal/adapter/inbound/httpapi/agent_test.go#TestLaunchResponse"
    shows: stand-in
  - test: "internal/adapter/outbound/temporalserver/agent_test.go#TestAgentResultWait"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/inbound/httpapi/agent.go
    names: [submitLaunch]
  - file: internal/app/launch/launch.go
    names: [Submit]
  - file: internal/adapter/outbound/temporalserver/agent.go
    names: [Start, Result]
---

# Temporal doesn't acknowledge an agent launch

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

Temporal may start the workflow even if the server doesn't receive a reply.

## Effect

The caller has to read the launch's result before submitting again. A second submission can run the prompt twice. Severity is 2 because the caller has to confirm whether the first launch ran.

## Cause

The connection can fail before the start arrives or before the server receives the answer. A later read of the result can fail in the same way. It answers 503 with `temporal-unavailable` and `Temporal didn't answer`, and another read starts nothing. The tests simulate a lost reply and a failed dial after the profile check. Probability is 2, a guess.

## Prevention

The server assigns one ID before the start and Temporal rejects a duplicate workflow ID.

## Detection

The server answers 503 with the problem code `temporal-unavailable` and a `Location` header with the launch ID. Its `request failed` log entry has the launch ID and the error from Temporal. afakt itself doesn't put the prompt into it. The error says:

```text
launch start was not acknowledged
```

## Handling

### What afakt does

The server allows up to five seconds for the start after the profile check. If it fails, the server returns the launch location and keeps the same workflow ID for any retries of the start call.

### What to do

Keep the launch ID, and read the cause in that log entry. Before sending another request, read `/api/v1/agent-launches/<id>/result` on the server's socket, which the `Location` header names. A 202 or a 200 means that the launch exists. A 404 means that Temporal has no record of it.

### Not built yet

A way to send a request again without starting a second launch. The plan is the work key.
