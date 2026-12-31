---
type: Fault
title: The API answer doesn't arrive in full
description: The TypeScript client can't finish reading an API answer.
x-afakt-id: 01mb3hbjazeqmscph8whfpy4yr
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6
  at: "2026-12-30T13:06:22Z"
x-afakt-fault-step: read-api-answer
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-code:
  - file: sdk/ts/src/client.ts
x-afakt-relations:
  handled-by: [../../../../../systems/afakt.yaml]
---

# The API answer doesn't arrive in full

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [afakt](../../../../../systems/afakt.yaml) | Fail | 2 | 2 | 4 | Reproduced | No |

The connection can close before the TypeScript client receives the whole reply.

## Effect

A read can leave the caller without the current state. A write can take effect while the caller is waiting for its answer. Severity is 2 because the caller needs to read the state before it can continue.

## Cause

A connection can close before all the bytes arrive, or the server can take too long to send them. The probability is a guess. At commit `0cd0e6279`, `//sdk/ts:vitest_test` uses a stand-in to cut a reply short. Other cases lose the connection after a write or let a read run out of time.

## Prevention

None.

## Detection

The error `The server did not answer in full.` marks a read that failed. When a reply to a write is missing, the error reads `The result of the request is unknown.`

## Handling

### What afakt does

The client has 10 seconds to get the whole answer. If a read loses its answer before then, the client can send it once more within the same limit. Each write goes out once.

### What to do

Check the connection and read the current state before trying the write again.

### Not built yet

The planned browser adapter translates these errors into messages for each screen.
