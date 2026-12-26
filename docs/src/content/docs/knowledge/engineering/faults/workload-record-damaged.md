---
type: Fault
title: afakt can't read a workload's boot record
description: Local workload reads lose the information saved at launch when the boot record is missing or unreadable.
x-afakt-id: 01maprxgxff358yytn0s39wxwd
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6
  at: "2026-12-25T14:15:00Z"
x-afakt-fault-step: read-boot-record
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: recover
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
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
---

# afakt can't read a workload's boot record

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Recover | 2 | 2 | 4 | Read in code | Stand in |

A local workload's folder remains, but afakt can't read its boot record, the file named `spec`.

## Effect

You can't tell which LLM profile the workload selected when it started. Before changing a credential, you may have to find the launch details yourself. Severity is 2 because the missing information can block that decision while the workload's files remain.

## Cause

The boot record is missing, contains invalid JSON, or afakt can't open it. Probability is 2, a guess because there is no count from ordinary use.

## Prevention

afakt stores the boot record in the private workload folder. It writes and closes a temporary file before renaming it to `spec`. Leave the file in place while you keep the workload.

## Detection

`afakt workload list --local` warns `local workload folder not listed`. With a known ID, `afakt workload view --local ID` shows `Damaged: spec: boot record:` and an `unknown` LLM profile.

## Handling

### What afakt does

For a folder created moments ago, afakt gives a missing record one second to appear. After that, `list` skips the folder and shows the other readable workloads. `view` still shows the information it can read, including disks, and omits `llm_profile` from JSON. These reads work with the server stopped.

### What to do

If the workload started moments ago, run the read again. Otherwise, use its ID and the `Folder` line to find the remaining files. Check the original launch command if you need to identify the profile. Back up work you need before deleting anything. Once you've saved it, you can delete the lost workload and start a new one.

### Not built yet

Nobody has decided how to restore an unreadable boot record.
