---
type: Fault
title: afakt can't delete a workload's files
description: macOS refuses to remove a file in the workload's folder, and delete says nothing about it.
x-afakt-id: 01mafnd2y0e8ktn110cd43b0fw
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T02:08:58Z"
x-afakt-fault-step: delete
x-afakt-fault-leads-to: not-cleaned-up
x-afakt-fault-response: none
x-afakt-fault-severity: 1
x-afakt-fault-probability: 1
x-afakt-fault-criticality: 1
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/afakt.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/provider_darwin.go
    names: [removeFiles]
  - file: internal/adapter/outbound/vmprovider/lost_darwin.go
    names: [watch]
---

# afakt can't delete a workload's files

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [afakt](../../../../../systems/afakt.yaml) | None | 1 | 1 | 1 | Reproduced | No |

After the workload stops, `delete` or `run --rm` removes its folder. macOS can refuse, such as when someone locked a file in Finder.

## Effect

The workload's disks stay on the Mac, with everything that was in them. Someone who deleted the workload for privacy believes that the files don't exist anymore. The folder is open only to the same user, so severity is 1.

## Cause

A locked file, or changed permissions. That's unusual in this folder, so probability is 1, a guess. Reproduced on an earlier commit by locking the disk file of a stand-in workload. The part of the code that removes the folder still ignores the error. The `run --rm` supervisor and caller use the same removal helper, and both ignore its result. Read in code for `run`.

## Prevention

None.

## Detection

For a workload that was running, `delete` returns 0 and says nothing. `run --rm` can return the command's status even if files stay. From reading the code, `list` then shows the workload or warns about its folder. For a lost one, `delete` reports the problem.

## Handling

### What afakt does

Nothing. It doesn't try again.

### What to do

To check, use `list --local` and run `delete` for any remaining workload from that operation. If the folder is still there, it either removes it or says why it can't.

### Not built yet

Nobody has decided whether `delete` should fail and show the folder that it couldn't remove.
