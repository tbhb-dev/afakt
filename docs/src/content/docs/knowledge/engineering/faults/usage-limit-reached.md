---
type: Fault
title: An account reaches its usage limit
description: The model provider refuses requests until the limit of the account starts over.
x-afakt-id: 01mam1k3z6e979c4h73t5zeh7m
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T12:50:00Z"
x-afakt-fault-step: request
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/app/llmgateway/gateway_test.go#TestGatewayAnswers"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/app/llmgateway/stream.go
    names: [forward, record]
---

# An account reaches its usage limit

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 3 | 6, critical | Reproduced | Stand in |

Each account has a limit for a period of time, such as 5 hours or a week. Once agents have used it up, each request gets status 429 from the provider.

## Effect

Every agent with that account waits, sometimes for hours. Severity is 2, because work stops without a loss.

## Cause

Parallel agents, or one long run. People can use the same account without afakt too. Probability is 3, a guess, because heavy use gets there from time to time. A stand-in for the provider reproduced the answer at `8b067635d`. How agents react comes from the design of the secrets, which describes tests with their programs. No afakt command starts the LLM gateway yet. It needs a server that answers model requests.

## Prevention

None. afakt doesn't count what's left of a limit.

## Detection

The server's log has a line `model request` with the status 429 and the outcome `upstream-error`. The agent's program may try again for minutes without telling anyone.

## Handling

### What afakt does

The LLM gateway passes the provider's answer on, with the fields that say when the limit starts over. It doesn't remember the limit, so new requests go to the provider too.

### What to do

Wait until the limit starts over. After that, run fewer agents at once.

### Not built yet

The plan is that the gateway remembers when the limit starts over. Until then, a new agent with that account wouldn't start.
