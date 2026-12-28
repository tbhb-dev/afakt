---
type: Fault
title: Someone leaves a workload running
description: Nobody uses a workload anymore, or its ID is lost, and it keeps its memory and disk.
x-afakt-id: 01maff46vbexhrhfshxan2pd9j
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T03:25:38Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: not-cleaned-up
x-afakt-fault-response: none
x-afakt-fault-severity: 1
x-afakt-fault-probability: 4
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: read-in-code
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
  can-cause: [mac-memory-short.md, mac-disk-full.md]
x-afakt-code:
  - file: internal/app/workload/start.go
    names: [Create]
  - file: internal/adapter/outbound/vmprovider/local/host.go
    names: [find]
---

# Someone leaves a workload running

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | None | 1 | 4 | 4 | Read in code | No |

A workload runs until its main process ends or someone deletes it. Without a command, it never ends by itself, and nobody may remember to delete it.

## Effect

While its main process runs, it uses memory until someone deletes it or the Mac restarts. Once that process has ended, only its files stay, and they take disk space until someone deletes them. Severity is 1.

## Cause

A closed terminal, a script that ends before its cleanup, or an agent that doesn't clean up. Each `run` without `--rm` also leaves its files on the disk after the command ends, which makes the probability 4. This comes from reading the code.

## Prevention

The manual page says to keep the ID. `run` prints the ID before launch unless the caller requests `--rm`, which asks for automatic deletion.

## Detection

None automatically. `afakt workload list --local` shows the state and age of the workloads that it lists, but only when someone runs it. A state of `running` doesn't say whether anyone still needs the workload.

## Handling

### What afakt does

Nothing.

### What to do

Find the ID with `afakt workload list --local`, then run `delete`.

### Not built yet

The plan has `prune`, a limit on how long a workload lives, and a timeout for an idle one.
