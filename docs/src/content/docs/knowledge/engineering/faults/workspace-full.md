---
type: Fault
title: A workload's workspace fills up
description: Work in /workspace needs more than its disk holds.
x-afakt-id: 01maff46v6eh8svd10ff496jhk
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:25:38Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: read-in-code
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
x-afakt-code:
  - file: internal/domain/workload/disks.go
    names: [workspaceSize]
---

# A workload's workspace fills up

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | None | 2 | 2 | 4 | Read in code | No |

`/workspace` holds 32 GiB by default. The [system disk](system-disk-full.md) is a separate one.

## Effect

Programs in the workload fail to write. Work stops until someone deletes files. Severity is 2.

## Cause

A large repository or build. How often work needs more is a guess.

The main command of `run` uses the same disk. Copying a repository with `create --repo` needs room there for the bundle, Git objects, and checked-out files. If a write fails, the [copy fails](repository-copy-fails.md#handling) and `create` deletes the workload. These cases come from reading the code.

## Prevention

Set a larger workspace disk at launch, as in `afakt workload create --local --disk workspace=64GiB`.

## Detection

None from afakt. The program that failed to write reports it, such as with:

```text
No space left on device
```

A full [system disk](system-disk-full.md) can give the same error.

## Handling

### What afakt does

Nothing. The workload still takes commands.

### What to do

Delete files in the workload. If the work needs more room, save the files you need and create a workload with a larger disk.

### Not built yet

Changing the size of a disk after launch.
