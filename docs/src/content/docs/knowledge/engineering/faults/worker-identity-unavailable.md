---
type: Fault
title: A worker can't read or save its ID
description: A named worker keeps running while it waits to save its ID and run number.
x-afakt-id: 01mb0rktb4eb6stfy6vzxskv13
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-29T11:24:00Z"
x-afakt-fault-step: start
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-response: recover
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/bootstrap/worker/worker_internal_test.go#TestRunIdentity"
    shows: real-service
  - test: "internal/app/workerreport/removed_internal_test.go#TestNewIDNotSaved"
    shows: stand-in
  - test: "internal/modules/workloads/internal/adapters/workeridentity/identity_test.go#TestBrokenRecord"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/workeridentity/workeridentity.go
    names: [Open, advance]
  - file: internal/modules/workloads/internal/adapters/workeridentity/identity.go
    names: [Open, advance]
  - file: internal/app/workerreport/workerreport.go
    names: [acquire, renew]
---

# A worker can't read or save its ID

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | Recover | 3 | 2 | 6, critical | Reproduced | Real service, Stand in |

A named `afakt worker` keeps its ID and run number in [its state folder](../../../manual/reference/commands/afakt/afakt-worker-start.1.md#files). It needs to read the file and save the next run number before it can use the ID.

The new program, `afakt-worker-next`, keeps only its run number in `worker.json` in its data folder, because its ID comes from the [join](../../rfcs/0023-spiffe-identities/joining.md). Until it has saved the next run number, it neither reports nor runs what it has, and logs this fault. A damaged file stays as it is.

## Effect

The worker can't report to the server until it saves the ID and run number. That also holds for the new ID that a running worker saves after someone removed it. It still answers health checks, and on a Mac it takes launches. Severity is 3 because someone may have to repair the file.

## Cause

In a test at `4ee908028`, a folder took the place of `worker.json`. The worker got its ID after the test removed the folder. Tests at that commit also reproduced damaged JSON, a wrong ID, and a run number that couldn't increase. A disk without room for the new file can also cause this, from reading the code. Probability is 2, a guess.

## Prevention

The worker locks a separate file before it reads the ID. It writes the whole new file before it replaces the old one.

## Detection

The log says `worker-identity-unavailable` with the state `unresolved`. The field `last_error` gives the reason. For a damaged file it includes `check worker.json`.

## Handling

### What afakt does

The worker leaves a damaged file alone. It checks again every 10 seconds and logs a change of error. After a removal, it keeps its lock and tries the new ID every 10 seconds, without reading the old file. Once it saves the file, it logs the state `ended` with the ID and run number. It then starts to report to the server.

### What to do

Check that the worker's account can read and write its state folder and that the disk has room. If the file needs repair, use the last ID and run number that the worker logged. Don't copy them from another computer. Check the log for the next run number.

### Not built yet

Nobody has decided how to recover the ID if both the file and the log are gone.
