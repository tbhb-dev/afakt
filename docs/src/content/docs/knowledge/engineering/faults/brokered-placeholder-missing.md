---
type: Fault
title: A request doesn't have the placeholder of its entry
description: A program in a workload sends a request that an entry of credentials covers, without the placeholder that the entry requires.
x-afakt-id: 01mb3xaz39fxwte4e7kfkhz48k
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T16:43:06Z"
x-afakt-fault-step: use-credential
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
  handled-by: [../../../../../systems/supervisor.yaml]
---

# A request doesn't have the placeholder of its entry

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | None | 2 | 2 | 4 | Assumed | No |

An entry of `credentials` can require its [placeholder](../../rfcs/0009-credential-brokering/rules.md#placeholders). A program sends a matching request with another token in that place, or with none.

## Effect

The program's request fails, and the site doesn't hear of it. Severity is 2, because work stops until a person corrects the setup, without loss.

## Cause

- The program has a token of its own, for example from its settings.
- It doesn't read any of the variables in `envNames`.
- It sends a password only after a `401`.

The probability is a guess.

## Prevention

None.

## Detection

None, because nothing can report it yet.

## Handling

### What afakt does

Nothing yet, because this part isn't built.

### What to do

Nothing yet, because nobody can reach this path.

### Not built yet

The plan has the workload proxy [answer `403`](../../rfcs/0009-credential-brokering/requests.md#a-request-that-matches) with the reason `PlaceholderMissing`. Git's own requests for reading are exempt. Once it's built, remove the program's own token, or add the variable that it reads to `envNames`. For a program that waits for a `401`, set `required: false`.
