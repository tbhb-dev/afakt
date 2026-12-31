---
type: Fault
title: A secret goes away while a workload uses it
description: Somebody deletes a secret, or takes away the right to use it, while requests of a workload run with it.
x-afakt-id: 01mb28e1cdeqmazhqra8jynvmg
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

# A secret goes away while a workload uses it

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | None | 2 | 2 | 4 | Assumed | No |

A person [deletes a secret or takes a right away](../../rfcs/0009-credential-brokering/requests.md#changes-to-a-running-instance), and a running workload uses it.

## Effect

In the planned design, the requests that run break off, and later ones don't get the credential. A clone of a private repository then fails. Severity is 2, because work stops until a person gives a secret again. The end of the access is what the person wanted.

## Cause

A person deletes or changes a right without knowing which workloads use it.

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

The first version can't take a value back. A running workload keeps it, also while the server is away. Only the end of the workload helps, and a person's order for that needs the server.

A later step brings [withdrawal](../../rfcs/0019-workload-trust-boundary/credentials.md#taking-a-credential-back). The server sends the entry's name without a value, and the supervisor passes that on to the workload proxy. Within 1 second, the proxy forgets the value and closes each connection that used it. Later requests go on without the credential. Nobody has decided what the workload shows then.

A broken supervisor-server connection delays the change. [After 5 minutes](../../rfcs/0019-workload-trust-boundary/credentials.md#while-the-server-is-away) without it (proposed), the proxy forgets the values anyway, and new matching requests get `503`.
