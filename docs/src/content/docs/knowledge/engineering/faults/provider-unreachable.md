---
type: Fault
title: The model provider is down or doesn't answer
description: An agent's model requests fail or wait, because the provider is away, silent, or overloaded.
x-afakt-id: 01mam1k3z2ev5v8jcb4kak4tbb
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
  - test: "internal/adapter/outbound/llmupstream/client_test.go#TestBlocked"
    shows: stand-in
  - test: "internal/app/llmgateway/stream_test.go#TestForwardRefuses"
    shows: stand-in
  - test: "internal/app/llmgateway/stream_test.go#TestForwardCuts"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/llmupstream/client.go
    names: [Send, headerTimeout, pieceTimeout]
  - file: internal/app/llmgateway/stream.go
    names: [unreachable, record]
---

# The model provider is down or doesn't answer

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 3 | 6, critical | Reproduced | Stand in |

The LLM gateway sends each model request to the provider. The provider can be down, or the server can lose its network. An answer can also begin and then stop.

## Effect

Agents wait or stop until the provider is back. Severity is 2, because their work stops without a loss.

## Cause

An outage at the provider, or a broken network between it and the server. Providers have outages from time to time, so probability is 3, a guess. Reproduced at `8b067635d` with a stand-in for the provider and a simulated clock. No afakt command starts the LLM gateway yet. It needs a server that answers model requests.

## Prevention

None.

## Detection

The agent's program shows `upstream-unreachable: the model provider gave no answer`. That can take up to 10 minutes if the provider accepts the request and doesn't send anything. An answer that stops for 5 minutes breaks off.

The server's log has a line `model request` for each request. Its outcome is `refused` without an answer, `cut-upstream` for one that broke off, and `upstream-error` for an error from the provider.

## Handling

### What afakt does

The agent gets status 502 if the provider doesn't send an answer. An error from the provider, such as a 529, gets to the agent unchanged. A request never goes out twice, because the provider may have acted on the first one. Whether to try again is up to the agent's program.

### What to do

Look at the provider's status page, and check the network of the computer with the server. Then wait, or start the agent again later.

### Not built yet

The plan has an error of its own, `upstream-timeout`, for an answer that didn't start in time.
