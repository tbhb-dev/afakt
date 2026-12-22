---
type: Fault
title: A workload's system disk fills up
description: Files in /tmp or the kept output of commands fill the guest's system disk, and commands stop working.
x-afakt-id: 01mafncnx8f4bb66cjj4fsg88h
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:27:03Z"
x-afakt-fault-area: workloads
x-afakt-fault-step: exec
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-disposition: ignore
x-afakt-fault-severity: 4
x-afakt-fault-occurrence: 3
x-afakt-fault-detection: 5
x-afakt-fault-evidence: observed
x-afakt-fault-priority: high
x-afakt-tests: []
x-afakt-code:
  - file: internal/guest/runtime/container.go
    names: [Execute, finish, replay]
  - file: internal/adapter/outbound/vmprovider/disks_darwin.go
    names: [diskSize]
---

# A workload's system disk fills up

| Area | Disposition | Priority | Severity | Occurrence | Detection | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Workloads | Ignore | High | 4 | 3 | 5 | Observed | No |

The container's files, `/tmp` and the output of every command share one system disk. When it's full, commands lose their output, fail, or hang.

## Effect

The command that fills the disk can lose its output and still exit with status 0, or never return. Later commands fail or hang as well. Even deleting the large file takes a command.

`/workspace` is on another disk and is intact, but commands can't read it. Severity is 4 because the workload needs repair, and nobody can run a command to repair it.

## Cause

The system disk holds 2 GiB, and it fills up from:

- **Files:** anything that a command writes to `/tmp`, or a program that it installs. This happened in a real workload on 2026-12-22.
- **Output:** the guest keeps the output of every command on this disk and never deletes it. A test reproduced this with the real guest code, and a file size limit in place of a full disk.

How often it happens in ordinary use is a guess.

## Prevention

None.

## Detection

Little. A later command may say `no space left on device`. The command that filled the disk can look as if it worked.

## Handling

### What afakt does

Nothing.

### What to do

Press Ctrl-C to leave an `exec`, or close the terminal window of a `shell`. If the workload no longer takes commands, `delete` still works, but it deletes `/workspace` too. Copy the workload's folder first if you need its files.

### Not built yet

The plan is that a command that runs out of space gets an error, and that the workload still runs the next one. It's also that the guest deletes old output.
