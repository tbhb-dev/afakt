---
type: Fault
title: The server is away during a model request
description: An agent's model request fails or breaks off, because the afakt server stopped.
x-afakt-id: 01mam1k3zwekbrw4x3ghfw1day
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T12:50:00Z"
x-afakt-fault-step: request
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/llmlink/client_test.go#TestServerGoneAndBack"
    shows: stand-in
  - test: "internal/adapter/outbound/llmlink/client_test.go#TestCuts"
    shows: stand-in
  - test: "internal/adapter/inbound/llmproxy/serve_test.go#TestRefusals"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
x-afakt-code:
  - file: internal/adapter/inbound/llmproxy/errors.go
    names: [refuseSend]
  - file: internal/adapter/inbound/llmproxy/serve.go
    names: [forward, answer]
  - file: internal/adapter/outbound/llmlink/client.go
    names: [New, Send]
---

# The server is away during a model request

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

A workload's supervisor passes the model requests of its agent to the server. The workload keeps running when the server stops, but its requests can't get through.

## Effect

The agent waits or gives up. An answer that had begun breaks off, and the agent has to ask again. Severity is 2, because work stops until the server is back.

## Cause

[A crash of the server](server-crash.md), an update, or [a restart of PostgreSQL](postgresql-down.md), which makes the server stop itself. Reproduced at `8b067635d` with a stand-in for the server. Probability is 2, a guess, as for a crash. No afakt command starts this path yet. It needs a supervisor that takes model requests, and a server that answers them.

## Prevention

None.

## Detection

The agent's program shows ``server-unavailable: the afakt server can't be reached. Start it with `afakt server start` ``. When the server stops in the middle of a request, the program sees only a broken connection.

## Handling

### What afakt does

A new request gets status 503 from the supervisor. It never makes a cut answer look complete, and never repeats a request. Once the server is back, the next request works without a restart of the workload.

### What to do

Start the server again. If the agent has given up by then, start it again too.

### Not built yet

The plan is that the system restarts the server everywhere.
