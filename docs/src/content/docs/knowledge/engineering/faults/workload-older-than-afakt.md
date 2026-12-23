---
type: Fault
title: A running workload is older than afakt
description: After an update, afakt may not understand a workload that the previous version started.
x-afakt-id: 01mafncw98fntbjytnknf62bxg
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:27:03Z"
x-afakt-fault-area: workloads
x-afakt-fault-step: attach
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: read-in-code
x-afakt-tests: []
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/lost_darwin.go
    names: [Adopt, Lost]
---

# A running workload is older than afakt

| Area | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| Workloads | Fail | 3 | 2 | 6, critical | Read in code | No |

A workload keeps running while someone updates `afakt`. Its record, its supervisor and its guest are still from the old version.

## Effect

If the new version stores or sends something differently, `exec`, `shell`, and `delete` don't work on the workload. The workload keeps running. Severity is 3 because it takes a person to repair.

## Cause

An update that changes where or how `afakt` stores a workload's record, or how it talks to the supervisor or the guest. Few changes affect those, so probability is 2, a guess. One did on 2026-12-22, when the default folder on a Mac moved to `~/Library/Application Support/dev.afakt/`. From reading the code, a later version doesn't find workloads in the old folder.

## Prevention

`afakt` uses only a few fields of the record, so other changes to it don't matter. No test uses a record from an older version.

## Detection

The command fails at once with an error that the workload doesn't exist or has stopped, although it's running.

## Handling

### What afakt does

The command fails. The workload keeps running.

### What to do

If the folder moved, set `AFAKT_VM_ASSETS` to the old one, as [afakt-workload(1)](../../../reference/commands/afakt/afakt-workload.1.md#moving-existing-workloads) describes. For any other change, use the version that created the workload, if you still have it. Otherwise, end its `afakt-workload` process by hand. Its files stay.

### Not built yet

Nobody has decided how long a new version supports workloads from an old one.
