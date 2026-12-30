---
type: Fault
title: A full disk refuses a record of a workload from the server
description: The disk with the workloads from the server has no space left when the supervisor or the worker writes a record of a start.
x-afakt-id: 01mb20wb57fdprqc0cm6q3gfag
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T23:10:00Z"
x-afakt-fault-step: write-record
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: retry
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/recorder_test.go#TestRecorderSteps"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/recorder_test.go#TestKeepStart"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/managed_test.go#TestRunStartWithoutRecord"
    shows: stand-in
  - test: "internal/adapter/supervisor/guesttest/record_test.go#TestRecordBeforeContainer"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/recorder.go
    names: [mark, saveStart, recordExit, keepStart]
  - file: internal/adapter/outbound/vmprovider/managed.go
    names: [recordStart]
  - file: internal/support/atomicfile/atomicfile.go
    names: [Record, Replace]
---

# A full disk refuses a record of a workload from the server

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | Retry | 3 | 2 | 6, critical | Read in code | Stand in |

A [workload from the server](../../../manual/reference/commands/afakt/afakt-workload.1.md#workloads-from-the-server) has records of its start in its folder. The disk is full, or otherwise refuses a write, when one of them is due. Nobody can create such a workload yet.

## Effect

The harm depends on which write fails:

- A launch that can't record its start fails, and doesn't leave a folder.
- A failed write of the boot record after that leaves the folder with only the start. The worker then [can't use the folder](worker-workload-folder-unread.md) until a person moves it away.
- A workload whose marker write fails doesn't get a container, and ends.
- A late write can still add the start time and the exit status. If the machine ends first, the server gets an end without one of them.

Severity is 3 because someone can lose the exit status of their work.

## Cause

Programs on the computer, or the workloads' own disks, take the space. Probability is 2, a guess. Tests with stand-ins make each step of each write fail, which also covers a disk that fails to sync.

## Prevention

Before it boots a workload, a named worker checks how much space the disk has. It doesn't keep any of it aside for the records, so a workload that writes a lot can leave none.

## Detection

A failed write of the marker shows in the supervisor's log as `no container without its record`. For the start time it has `start time not recorded yet`, and for the exit status `exit status not recorded yet`. The log can be on the same full disk, so a line can be missing.

## Handling

### What afakt does

It never acts on a record that isn't on the disk. The supervisor tries the start time and the exit status again every second until it shuts down, with one last try then. It takes each time once, and a late write has that one.

### What to do

Free space on the disk with the workloads. A supervisor that still runs then adds the missing records by itself.

### Not built yet

Nobody has decided how a worker keeps space for these records.
