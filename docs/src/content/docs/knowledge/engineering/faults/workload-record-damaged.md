---
type: Fault
title: afakt can't read a workload's boot record
description: The record that afakt saved at launch is missing or unreadable, so nobody can use or delete the workload while its supervisor runs.
x-afakt-id: 01maprxgxff358yytn0s39wxwd
x-afakt-fault-status: approved
generated:
  by: codex/gpt-6
  at: "2026-12-25T14:15:00Z"
x-afakt-fault-step: read-boot-record
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 3
x-afakt-fault-probability: 1
x-afakt-fault-criticality: 3
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/list_test.go#TestLocalLLMProfile"
    shows: stand-in
  - test: "test/e2e/afakt/afakt_test.go#TestScripts"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/list.go
    names: [describe]
  - file: internal/adapter/outbound/vmprovider/view.go
    names: [viewBoot]
  - file: internal/adapter/outbound/vmprovider/lost.go
    names: [Lost, Adopt]
---

# afakt can't read a workload's boot record

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Fail | 3 | 1 | 3 | Read in code | Stand in |

A local workload's folder remains, but afakt can't read its boot record, the file named `spec`.

## Effect

While the workload's supervisor runs, `exec`, `shell`, and `delete` refuse the workload, so afakt can't stop it. You also can't tell which LLM profile it selected when it started, which can matter before you change a credential. Severity is 3 because a person has to end the supervisor by hand. The files stay.

## Cause

A failing disk, or another program that changes or removes the file. Probability is 1, a guess, because afakt puts the file in place only when it's complete. Tests with stand-ins show what `list` and `view` do. The rest comes from reading the code.

A [`create` that ends partway](create-interrupted.md) can leave a folder without a record too, but only before a virtual machine starts there.

## Prevention

afakt writes the record to a temporary file and then renames it to `spec`. The workload's folder is private to your account.

## Detection

- **`exec`, `shell`, and `delete`** fail with `workload stopped boot record:` and the cause, although the supervisor still runs.
- **`afakt workload list --local`** leaves the workload out and warns `local workload folder not listed`. If the file is missing, the reason is `it has no boot record`.
- **`afakt workload view --local ID`** says `spec: boot record:` and the cause after `Damaged`. The LLM profile is `unknown`.

## Handling

### What afakt does

`list` still shows the other workloads, and `view` shows what it can read, such as the state and the disks. If the supervisor is gone, `delete` works and removes the folder. A new folder gets one second for its record to appear.

### What to do

1. Find the workload's folder. `view` shows it after `Folder`. The warning from `list` names it too, but not the workload's ID.
2. If you need its files, [copy the work disk](main-process-ends-first.md#what-to-do) now. The next steps end everything that runs in the workload and remove its files, and you can't undo that.
3. Try `afakt workload delete --local ID`. You're done if that works.
4. If it fails with `workload stopped`, or you don't have the ID, end the supervisor by hand. The file `process` in the folder starts with its process ID. If `ps -p PID` shows `afakt-workload`, run `kill PID`. Otherwise, the supervisor has already ended.
5. Once the supervisor has ended, run `delete` again, or remove the folder by hand if you don't have the ID. After `run --rm`, the supervisor may have removed the folder already.

### Not built yet

Nobody has decided how to restore an unreadable boot record, or how `delete` could stop a workload without one.
