---
type: Fault
title: A built-in service stops working
description: Temporal, the message bus or the database fails inside the running server, which still says that it's ready.
x-afakt-id: 01mafp26w2fbvssdcrp4rmvd4d
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T21:02:38Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
  can-cause: [agent-result-lost.md, agent-launch-unacknowledged.md]
x-afakt-code:
  - file: internal/bootstrap/server/server.go
    names: [runServer]
  - file: internal/adapter/inbound/httpapi/health.go
    names: [RegisterAPI]
  - file: internal/support/health/health.go
    names: [Health, Enable]
  - file: internal/adapter/inbound/httpapi/secrets.go
    names: [secretProblem]
  - file: internal/app/llmgateway/gateway.go
    names: [unresolved]
  - file: internal/adapter/outbound/temporalserver/server.go
    names: [Start]
  - file: cmd/afakt-server-next/run.go
    names: [serve, start]
  - file: internal/platform/health/health.go
    names: [Handler, readyz]
  - file: internal/platform/health/registry.go
    names: [Ready]
  - file: internal/platform/events/nats/bus.go
    names: [Start, Connected]
  - file: internal/platform/temporalserver/server.go
    names: [Start]
  - file: internal/modules/models/internal/app/modelrequest.go
    names: [unresolved]
---

# A built-in service stops working

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 4 | 2 | 8, critical | Reproduced | No |

By default, Temporal, the message bus and the database all run inside the server's process. One of them can fail while the process goes on.

## Effect

The server says that it's ready while it can't do its job, which hides the problem. If that's the built-in Temporal, nobody can start an agent or read a result until the restart, and a launch that runs can end without a result. A server without a folder for data [loses all launches and their results](agent-result-lost.md) at the restart. Severity is 4 because people lose that work. If the message bus fails, a signed webhook about a pull request gets status 503, and the server can't store or read the inputs and outputs of workloads.

## Cause

- **A full disk** under the database file. Reproduced on Linux at `00763aa28`: a real server on a full disk still answered 200 to `/readyz`. Since then, the history of the built-in Temporal is in the same folder, and nobody has tried a full disk again.
- **A bug** that stops one service and not the whole process. A trial did stop all three services, and `/readyz` still answered 200, but nobody recorded its commit.

Nobody has seen one fail in ordinary use, so probability is 2, a guess.

## Prevention

None.

## Detection

The health routes don't show it. `/readyz` and `/api/v1/health` still answer 200. `/readyz` checks services that run outside the server, and whether [the server's own files](server-folder-deleted.md) are still there. It doesn't check whether the built-in services still work.

If the database or the message bus fails, the server's log can have `couldn't look for silent reservations, and tries again` or `couldn't clean up workload content, and tries again`. A request that needs the failed service shows it too:

- **Temporal doesn't answer.** The start of an agent launch, or a read of its result, fails with status 503 and `temporal-unavailable`. The message is `Temporal did not acknowledge the launch` or `Temporal didn't answer`.
- **The server can't read the database.** Model requests fail with status 503, `database-unavailable`, and `afakt can't read its database`. Most requests about secrets, LLM profiles, and new agent launches fail with status 500.
- **The server can't write to the database.** Model requests that have to load a secret fail with status 503, `audit-unavailable`, and `the audit log can't be written`.

## Handling

### What afakt does

It answers those requests with an error. It doesn't start the service again.

### What to do

1. If the disk is full, [free some space](mac-disk-full.md#what-to-do) and try again. A restart doesn't free any.
2. If that doesn't help, read the results that you need, if the server still returns them. Without a folder for data, a restart deletes all agent launches in the built-in Temporal and [their results](agent-result-lost.md). With one, the history is in a file. In a test, a finished launch kept its result after the server got a `SIGKILL`. Nobody has tried that after Temporal itself failed.
3. If the server uses the built-in Temporal, a restart can end a running launch. [Check each worker for a running launch](../../../manual/reference/commands/afakt/afakt-worker-start.1.md#before-you-restart-a-worker) now, even if Temporal doesn't answer, because its agent can still be at work. Save its files, and wait until it ends.
4. Restart the server.
5. Follow [the steps for launches and workers](agent-result-lost.md#what-to-do) if the server uses the built-in Temporal. They say whether the workers have to restart too. Leave the workers alone if you have a Temporal service of your own.

### Not built yet

The plan is that `/readyz` covers these services too, and an alarm when the server isn't ready.
