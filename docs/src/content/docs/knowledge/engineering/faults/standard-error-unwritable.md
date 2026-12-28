---
type: Fault
title: afakt can't write to standard error before a start
description: The file or pipe for standard error takes no bytes, so afakt gives up before the workload starts.
x-afakt-id: 01maymbncxfbptvs4xvfx5cq0t
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-28T15:30:00Z"
x-afakt-fault-step: start
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/app/workload/start_internal_test.go#TestRunWithoutID"
    shows: stand-in
  - test: "internal/app/workload/repository_internal_test.go#TestCreateRepository"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
x-afakt-code:
  - file: internal/app/workload/start.go
    names: [Run, create]
  - file: internal/app/workload/repository.go
    names: [CreateWithRepository, writeRepositoryMessage]
---

# afakt can't write to standard error before a start

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

Before they start a new workload, `run` without `--rm` writes the workload's ID to standard error, and `create --repo` writes which commit it copies. If that write fails, the command doesn't start the workload.

## Effect

The workload doesn't start. Severity is 2, because the work waits until someone gives `afakt` a working standard error.

The command doesn't leave a workload folder, a process, or a bundle of the repository behind it. A first start on a computer also makes folders and empty disks, which do remain for later starts.

## Cause

- **The disk under a log file is full,** as with `2>run.log`.
- **The reader of a pipe has ended,** as with a log collector that crashed.

Probability is 2, a guess. Reproduced both on Linux at `f4a7102c8` with the real program and temporary folders, for `run` and for `create --repo`. A write to `/dev/full` fails like one to a full disk, and a pipe with a closed reading end acts like one whose reader has ended.

A standard error that's closed, as with `2>&-`, isn't this fault. In the same trials, `run` found `/dev/null` in its place, wrote the ID there, and went on with the start. The rest comes from reading the code: you don't see the ID, but `afakt workload list --local` shows a workload that started. `run --rm` doesn't write the ID, so this fault doesn't stop its start.

## Prevention

None.

## Detection

None. The error would go to the same standard error, so you don't see any message. Only the exit status shows that the command failed:

| Standard error | `run` | `create --repo` |
| --- | --- | --- |
| A file on a full disk | 125 | 1 |
| A pipe without a reader | A `SIGPIPE` ends it, which a shell shows as 141 | A `SIGPIPE` ends it, which a shell shows as 141 |

## Handling

### What afakt does

It gives up before it starts the virtual machine. `run` does that because the ID has to be out before the command can take your terminal. `create --repo` treats a message that it can't write as a failed start.

### What to do

Run the command again with a standard error that works. Free space on the disk that has the log file, or start the reader of the pipe again. To see the error itself, run the command in a terminal without a redirection. There's nothing to delete.

### Not built yet

Nothing.
