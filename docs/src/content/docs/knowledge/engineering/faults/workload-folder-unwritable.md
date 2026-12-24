---
type: Fault
title: A workload's folders are unavailable
description: afakt can't create or prepare the local workload's folders or open a required file.
x-afakt-id: 01mahxmpxbfgxbdgc1dzh5tjd2
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T03:25:38Z"
x-afakt-fault-step: prepare
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: read-in-code
x-afakt-tests: []
x-afakt-code:
  - file: internal/bootstrap/localworkload/local_darwin.go
    names: [prepare, provider, create]
  - file: internal/adapter/outbound/vmprovider/provider_darwin.go
    names: [Launch, spawn]
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
  can-cause: [files-undeletable.md]
---

# A workload's folders are unavailable

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Fail | 2 | 2 | 4 | Read in code | No |

afakt can't read or write a folder or file it needs to start a local workload.

## Effect

The workload can't start. Severity is 2 because a person needs to correct the local storage settings.

## Cause

A file is in place of a folder, afakt lacks write permission on a folder, or the storage is unavailable. Probability is 2, a guess. Read in code for `run`.

## Prevention

afakt checks the control socket path and makes its folders private before preparing disks.

## Detection

`run` reports the underlying file or folder error and returns status 125. When it has printed an ID already, the ID alone doesn't mean the workload started.

## Handling

### What afakt does

It aborts the launch. A failure after afakt creates a workload folder can leave partial files if cleanup also fails.

### What to do

Check the selected local folders, their permissions, and available space. Correct the cause and try again. Use `list --local` to check whether a partial workload remains.

### Not built yet

Nobody has decided how to report a failure to remove leftover files from a failed start.
