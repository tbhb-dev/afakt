---
type: Fault
title: A site sends the secret back in its answer
description: The head of an answer repeats the token that afakt added, and afakt refuses the answer.
x-afakt-id: 01mb28e1bnegj9gz9jrb8146s2
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T01:18:32Z"
x-afakt-fault-step: forward-answer
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: exposed
x-afakt-fault-response: none
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: assumed
x-afakt-tests: []
x-afakt-code:
  - file: internal/adapter/inbound/llmproxy/proxy.go
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
---

# A site sends the secret back in its answer

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | None | 4 | 2 | 8, critical | Assumed | No |

The head of a site's answer to a request with a credential [repeats the token](../../rfcs/0009-credential-brokering/requests.md), or the header with it.

## Effect

The secret can get into the guest, where every program could copy it. Severity is 4 for that reason. afakt plans to answer `502` in place of such a head. It doesn't search bodies, so an entry mustn't cover an address that returns the headers of a request in its body.

## Cause

An entry covers an address that returns parts of a request, for example one that exists to test clients.

The probability is a guess.

## Prevention

None.

## Detection

None, because nothing can report it yet. The design gives the reason `SecretInAnswer`.

## Handling

### What afakt does

Nothing yet, because this part isn't built.

### What to do

Nothing yet, because nobody can reach this path.

### Not built yet

The plan has the server refuse such a head.
