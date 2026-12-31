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
  handled-by: [../../../../../systems/supervisor.yaml]
---

# A request with a credential breaks off

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | None | 2 | 2 | 4 | Assumed | No |

The workload proxy [calls the site itself](../../rfcs/0009-credential-brokering/proxy.md#who-adds-the-credential) for each request with a credential, so a clone or a push goes from the proxy to the site. The connection can end partway.

## Effect

Git fails the clone, the fetch, or the push. Severity is 2, because work stops or gets much slower until somebody tries again, without loss.

## Cause

The site's connection breaks, or a limit of the request ends it. A restart of the server alone need not interrupt a transfer, because the request doesn't go through the server.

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

The plan lets the program try again. Reading with Git comes in [a later step](../../rfcs/0019-workload-trust-boundary/steps.md#the-steps), and a push waits for snapshots.

The first version has no limit on how long the server may be away. Renewal and withdrawal come in a later step, with [a limit of 5 minutes](../../rfcs/0019-workload-trust-boundary/credentials.md#while-the-server-is-away) (proposed). At that point, the supervisor tells the proxy to forget the values. Running requests end, and new matching ones get `503`. Requests without a matching entry go on.
