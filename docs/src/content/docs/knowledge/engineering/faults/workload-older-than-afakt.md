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
x-afakt-fault-disposition: fail
x-afakt-fault-severity: 4
x-afakt-fault-occurrence: 2
x-afakt-fault-detection: 2
x-afakt-fault-evidence: read-in-code
x-afakt-fault-priority: low
x-afakt-tests: []
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/lost_darwin.go
    names: [Adopt, Lost]
---

# A running workload is older than afakt

| Area | Disposition | Priority | Severity | Occurrence | Detection | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Workloads | Fail | Low | 4 | 2 | 2 | Read in code | No |

A workload keeps running while someone updates `afakt`. Its record, its supervisor and its guest are still from the old version.

## Effect

If the new version stores or sends something differently, `exec`, `shell`, and `delete` don't work on the workload. The workload keeps running. Severity is 4 because it takes a person to repair.

## Cause

An update that changes how `afakt` stores the ID or the key, or how it talks to the supervisor or the guest. Occurrence is 2, a guess, because few changes affect those.

## Prevention

`afakt` reads only the ID and the key from the record, so other changes to it don't matter. No test uses a record from an older version.

## Detection

The command fails at once with an error that the workload doesn't exist or has stopped, although it's running.

## Handling

### What afakt does

The command fails. The workload keeps running.

### What to do

Use the version that created the workload, if you still have it. Otherwise, end its `afakt-workload` process by hand. Its files stay.

### Not built yet

Nobody has decided how long a new version supports workloads from an old one.
