---
type: Fault
title: A stored workload has an invalid spec
description: The server refuses to show the workload and logs its ID without the spec.
x-afakt-id: 01mb0rbvm2f31rhrm9cenhcshd
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6
  at: "2026-12-29T11:24:49Z"
x-afakt-fault-step: read-workload
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-response: fail
x-afakt-fault-severity: 3
x-afakt-fault-probability: 1
x-afakt-fault-criticality: 3
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/bootstrap/server/workloads_internal_test.go#TestWorkloadAfterRestart"
    shows: real-service
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/store/records/workloads.go
    names: [ReadWorkload]
  - file: internal/adapter/inbound/httpapi/workloads.go
    names: [registerWorkloads]
---

# A stored workload has an invalid spec

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 3 | 1 | 3 | Reproduced | Real service |

The server can read a workload's row, but its spec doesn't match the schema.

## Effect

Nobody can read that workload through the API. Other records remain available. Severity is 3 because a person has to repair the record.

## Cause

Another program writes a spec with a missing field or an extra one. Probability is 1, a guess, because the server itself can't create a workload yet. At `0d693e51d`, a test put an extra field in a spec in SQLite and asked for the workload after a restart. The server refused it. The same check for PostgreSQL comes from reading the code.

## Prevention

Both databases require a JSON object. The server checks the whole spec against the schema before it answers.

## Detection

The request returns status 500 with `internal-error`. The server logs `invalid spec for` followed by the workload ID.

## Handling

### What afakt does

The server leaves the row alone. It keeps the spec out of the error and the log because a command can contain private data.

### What to do

Use the trace ID in the answer to find the workload ID in the log. Check what wrote the record. Keep a private copy of the database before you try to restore the record from a good copy.

### Not built yet

Nobody has decided how to repair a spec through the API.
