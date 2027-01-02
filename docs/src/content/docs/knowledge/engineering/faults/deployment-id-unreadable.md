---
type: Fault
title: The database doesn't give its deployment ID
description: The server starts, but can't build the names of its secrets, so it doesn't give one out or create one.
x-afakt-id: 01maykzj8zewa97mjr8t0h1y9f
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-28T15:24:00Z"
x-afakt-fault-step: open-database
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 1
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/app/secrets/start_test.go#TestStartWithoutDeploymentID"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/app/secrets/start.go
    names: [Start]
  - file: internal/adapter/outbound/store/records/deployment.go
    names: [DeploymentID]
  - file: internal/app/llmgateway/gateway.go
    names: [unresolved]
  - file: internal/modules/secrets/internal/app/secret_start.go
    names: [Start]
  - file: internal/platform/database/deployment.go
    names: [DeploymentID]
  - file: internal/modules/models/internal/app/modelrequest.go
    names: [unresolved]
---

# The database doesn't give its deployment ID

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 4 | 1 | 4, critical | Reproduced | Stand in |

Each database has an ID, and the names of its values in the keychain contain it. At its start, the server reads the ID. The ID is what keeps the values of two servers apart.

## Effect

The server runs, and lists secrets and LLM profiles, but can't give out a value or create a secret. Model requests of every workload fail, and so does a start from afakt's private image. It stays so until a start reads the ID. An agent that's at work can end its turn. After `run --rm` or an agent launch, afakt then removes the workload with the agent's files. Severity is 4, because people can lose that work.

## Cause

A read of the database fails at the start, or its table of IDs has no row. That takes a damaged database, a failing disk, or another program that changes it, so probability is 1, a guess. Reproduced at `f4a7102c8` on Linux with a real server and SQLite database, by deleting the row. A stand-in replaced the keychain. Nobody has tried a read that fails once.

## Prevention

None.

## Detection

At its start, the server logs `secrets unavailable: the database didn't give its ID` with the reason, such as `read deployment ID`. After that:

- **A new secret, or its dry run:** `secret-store-unavailable` with status 503, and `the store failed, see the server's log`. The log has `check new secret: secret store unavailable`.
- **Model requests:** status 503, `secret-store-unavailable`, with `afakt can't get its secret right now`, from reading the code.
- **A pull of the private image:** the same code, with status 503.
- **The LLM profile:** in the list, its state stays `not-loaded`. If you ask for that one profile, it's `unavailable`, with the reason `secret-store-unavailable`.

These messages blame the store of secrets, but the keychain isn't at fault.

## Handling

### What afakt does

The server starts anyway, and logs the reason. It refuses each use of a value, and writes none.

### What to do

The server has to restart. Stopping it breaks off open model requests. With the built-in Temporal, it can also end a running agent launch. Without a folder for data, it [loses all launches and their results](agent-result-lost.md). Read the results that you need first. Before you stop the server, [check each worker for a running launch](../../../manual/reference/commands/afakt/afakt-worker-start.1.md#before-you-restart-a-worker). Save its files, and wait until it ends. Then restart the server. With the built-in Temporal, follow [the steps after a restart](agent-result-lost.md#what-to-do). If the log says the same after the restart, a failing disk or another program got at the database. Keep it, because the values in the keychain have the ID in their names, and [put back a copy that fits the keychain](secrets-database-mismatch.md#what-to-do). There's also a page on [a damaged database file](database-file-damaged.md).

### Not built yet

Nobody has decided how the answers should point to the ID instead of the store.
