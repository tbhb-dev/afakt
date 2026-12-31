---
type: Fault
title: A site refuses a credential that afakt added
description: A request with a credential from a workload gets 401, because the site doesn't accept the secret.
x-afakt-id: 01mb28e19efqzt4zchy1kmy1fj
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T01:18:32Z"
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

# A site refuses a credential that afakt added

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | None | 2 | 2 | 4 | Assumed | No |

A program in a workload sends a request to an address that an entry of [`credentials`](../../rfcs/0009-credential-brokering/rules.md) covers. The [workload proxy](../../rfcs/0019-workload-trust-boundary/processes.md#who-does-what) adds the secret, and the site refuses it.

## Effect

The program gets the site's `401`, so a clone or a call fails. Severity is 2, because work stops until a person fixes the secret, without loss.

## Cause

Somebody typed the value wrong, or the site's token ran out or somebody revoked it. afakt has no way to check the value of an `http-basic` or `http-token` before a request uses it.

The probability is a guess.

## Prevention

None.

## Detection

None, because nothing can report it yet. Only the workload proxy sees the site's answer, so the design has it report the refusal. The secret then has `SecretRefused` until a request with it succeeds.

## Handling

### What afakt does

Nothing yet, because this part isn't built.

### What to do

Nothing yet, because nobody can reach this path.

### Not built yet

The plan has the workload proxy [return the `401` to the program](../../rfcs/0009-credential-brokering/requests.md#answers), and report the refusal for the secret's state.
