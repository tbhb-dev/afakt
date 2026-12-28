---
type: Fault
title: A workload's workspace fills up
description: Work in /workspace needs more than its disk holds.
x-afakt-id: 01maff46v6eh8svd10ff496jhk
x-afakt-fault-status: approved
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:25:38Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: none
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: read-in-code
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
  can-cause: [main-process-ends-first.md]
x-afakt-code:
  - file: internal/domain/workload/disks.go
    names: [workspaceSize]
---

# A workload's workspace fills up

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | None | 4 | 2 | 8, critical | Read in code | No |

`/workspace` holds 32 GiB by default. The [system disk](system-disk-full.md) is a separate one.

## Effect

Programs in the workload fail to write. If the main process ends because of that, [the whole workload ends with it](main-process-ends-first.md), and nobody can read its files through afakt anymore. Severity is 4 because people can lose running work. Otherwise, work stops until someone deletes files.

## Cause

A large repository or build. How often work needs more is a guess.

The main command of `create` or `run` uses the same disk. Copying a repository with `create --repo` needs room there for the bundle, Git objects, and checked-out files. If a write fails, the [copy fails](repository-copy-fails.md#handling) and `create` deletes the workload. These cases come from reading the code.

## Prevention

Set a larger workspace disk at launch, as in `afakt workload create --local --disk workspace=64GiB`.

## Detection

None from afakt, except when [copying a repository](repository-copy-fails.md#detection) fails. The program that failed to write reports it, such as with `No space left on device`. A full [system disk](system-disk-full.md) can give the same error.

## Handling

### What afakt does

Nothing. While the main process runs, the workload still takes commands. After it ends, `exec` and `shell` refuse the workload. `run --rm` then deletes the workload with its files, even if the main process failed.

### What to do

If the workload is still `running`, check the space with `afakt workload exec --local ID -- df -h /workspace`. You can't undo a deletion, so choose with care. Delete what you don't need there, and repeat the command that failed.

If it's `exited`, don't run `delete` yet, because that removes `/workspace`, and you can't undo it. [Copy the files](main-process-ends-first.md#what-to-do) first.

For work that needs a lot of space, start a workload with a larger disk and without a main command, and run the work with `exec`. The files then stay within reach if the disk fills up.

### Not built yet

Changing the size of a disk after launch.
