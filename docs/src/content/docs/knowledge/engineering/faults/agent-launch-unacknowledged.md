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
  - test: "internal/app/agent/launch_test.go#TestSubmit"
    shows: stand-in
  - test: "internal/app/agent/launch_test.go#TestLimits"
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
  - file: internal/app/agent/launch.go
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

The connection can fail before the start arrives or before the server receives the answer. A later read of the result can fail in the same way. The tests simulate a lost reply, a failed dial, and a start that runs into the time limit. Probability is 2, a guess.

## Prevention

The server assigns one ID before the start and Temporal rejects a duplicate workflow ID.

## Detection

The server answers 503 with the problem code `temporal-unavailable` and a `Location` header with the launch ID. It says `Temporal did not acknowledge the launch. The workflow may have started. Read the result at Location before you submit again`.

In the server's log, the entry for the failed request says `launch start was not acknowledged`, with the launch ID before it and the error from Temporal after it. afakt itself doesn't put the prompt into it.

If a later read of the result fails too, it answers 503 with the same code and `Temporal didn't answer`.

## Handling

### What afakt does

The server allows up to five seconds for the start after the profile check. If it fails, the server returns the launch location and keeps the same workflow ID for any retries of the start call.

### What to do

Keep the launch ID, and read the cause in that log entry. Before sending another request, read `/api/v1/agent-launches/<id>/result` on the server's socket, which the `Location` header names. A 202 or a 200 means that the launch exists. After a 503, read it again later, which starts nothing. A 404 means that Temporal has no record of it. If a server with the built-in Temporal, but without a folder for data, restarted since the launch, the launch may have run anyway. Then follow the steps for [a lost result](agent-result-lost.md#what-to-do) first.

### Not built yet

The plan has two parts. An [`Idempotency-Key`](../architecture/08-crosscutting-concepts.md#idempotency-and-concurrency) lets a caller repeat the request and get the first result. A [work key](../../terms/work-key.md) refuses a second launch while the first one is live.
