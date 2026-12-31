---
type: Fault
title: A worker can't read a workload's folder
description: A named worker can't read a folder or a record of a workload from the server, so its list of instances may lack one.
x-afakt-id: 01mb1zg60bfphs5005d48wc568
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T23:00:00Z"
x-afakt-fault-step: scan-folders
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: stop
x-afakt-fault-severity: 3
x-afakt-fault-probability: 1
x-afakt-fault-criticality: 3
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/list_test.go#TestDamagedFolders"
    shows: stand-in
  - test: "internal/app/workerreport/starts_internal_test.go#TestUnreadFolders"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/managed.go
    names: [Starts, look]
  - file: internal/app/workerreport/starts.go
    names: [entries, sayUnread]
  - file: internal/app/workload/slot.go
    names: [Gate]
---

# A worker can't read a workload's folder

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | Stop | 3 | 1 | 3 | Reproduced | Stand in |

A named worker keeps each [workload from the server](../../../manual/reference/commands/afakt/afakt-workload.1.md#workloads-from-the-server) in a folder with records of its instance. The worker can't read one of them, finds damage in it, or sees it contradict another one. Nobody can create such a workload yet.

## Effect

The worker can't say which instances it has, so it takes no new work until a person or time fixes the folder. Running workloads go on. Severity is 3 because a person has to act unless the cause passes by itself.

## Cause

Another program changed a file or its rights, the disk is failing, or the worker ended between making a folder and writing its first record. Probability is 1, a guess. Tests with stand-ins cause each kind.

Reproduced at `c7e138889` on Linux with a real virtual machine and a named worker built from that commit. `chmod 000` on the folder of an ended instance gave the log line below and `Ready` false with `WorkloadFoldersUnread`. After `chmod 700`, the worker read the folder again at a later report.

## Prevention

A record goes to a new file, which the worker syncs and renames into place before it syncs the folder. The folders are private to the worker's account.

## Detection

The worker's log has `workload folders not read, so the list of starts isn't complete`, with the path of each folder and the reason, once for each change. Its reports have `Ready` false with the reason `WorkloadFoldersUnread`, which `afakt worker list` shows. The reason for a folder without any record is `it has no record of its start`. The log line and this reason are the ones on `main`, which calls an instance a start.

## Handling

### What afakt does

It reports the instances that it can read, and says that the list isn't complete. It takes no launch, and reads the folders again for each report. A passing fault heals by itself. It changes and deletes nothing in such a folder.

### What to do

1. Read the worker's log for the folder's path and the reason.
2. Fix what the reason says, such as the folder's rights. The folder and its files belong to the worker's account, with no rights for others.
3. For a damaged record, keep a copy of the folder first, because it can have the only copy of someone's work. Then move the folder away. The server declares its instance `lost` once a complete report leaves it out, and that can't be undone.

### Not built yet

Nobody has decided how to repair a damaged record.
