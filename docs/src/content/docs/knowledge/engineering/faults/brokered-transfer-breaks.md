---
type: Fault
title: A request with a credential breaks off
description: A long request with a credential, such as a clone or a push, ends partway.
x-afakt-id: 01mb28e1b0fc9rzmqr9j7ea4qq
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T01:18:32Z"
x-afakt-fault-step: forward-request
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: assumed
x-afakt-tests: []
x-afakt-code:
  - file: internal/adapter/inbound/llmproxy/proxy.go
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
---

# A request with a credential breaks off

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | None | 2 | 2 | 4 | Assumed | No |

The server [forwards each request with a credential](../../rfcs/0009-credential-brokering/requests.md), so a clone or a push goes through it. The connection can end partway.

## Effect

Git fails the clone, the fetch, or the push. Severity is 2, because work stops or gets much slower until somebody tries again, without loss.

## Cause

The server or its connection to the workload goes down, or the site's connection breaks. A limit of the request can end it too.

The probability is a guess.

## Prevention

None.

## Detection

None, because nothing can report it yet. A later request gets `503` while the server is down.

## Handling

### What afakt does

Nothing yet, because this part isn't built.

### What to do

Nothing yet, because nobody can reach this path.

### Not built yet

The plan lets the program try again. Requests without a matching entry go on.
