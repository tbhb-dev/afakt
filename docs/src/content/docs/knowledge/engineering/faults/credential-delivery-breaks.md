---
type: Fault
title: A workload's credentials don't arrive
description: The supervisor doesn't get the values of a workload's credentials, or can't pass them on to the workload proxy.
x-afakt-id: 01mb3hdre2egtbm0g5835dmjac
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T13:00:45Z"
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
  - file: internal/adapter/supervisor/guest.go
  - file: internal/modules/workloads/internal/adapters/workloadapi/client.go
    names: [Credentials, ModelToken, Bundle]
  - file: internal/modules/workloads/internal/adapters/supervisor/credentials.go
    names: [credentials, takeCredentials]
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
---

# A workload's credentials don't arrive

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | None | 2 | 2 | 4 | Assumed | No |

The supervisor requests [the values of a workload's credentials](../../rfcs/0019-workload-trust-boundary/credentials.md#from-the-server-to-the-proxy) from the server, and passes them on to the workload proxy.

## Effect

The workload doesn't start. Nobody loses work. Severity is 2.

## Cause

The server is away or refuses, or its answer breaks off. A pipe to a proxy that ended breaks too.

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

The plan has the instance fail before any container starts, with an error that has the entry's name and never a value. A workload doesn't run with only some of its credentials, because its requests would then go out without them.
