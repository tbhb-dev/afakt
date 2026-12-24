---
type: Fault
title: A workload's system disk fills up
description: Files in /tmp or the kept output of commands fill the guest's system disk, and commands stop working.
x-afakt-id: 01mafncnx8f4bb66cjj4fsg88h
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T22:25:00Z"
x-afakt-fault-step: exec
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: none
x-afakt-fault-severity: 3
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 9
x-afakt-fault-evidence: observed
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/workload.yaml]
x-afakt-code:
  - file: internal/guest/runtime/process_linux.go
    names: [record, ReadFrom]
  - file: internal/guest/tasklog/log.go
    names: [Create, Fail]
  - file: internal/adapter/outbound/vmprovider/disks.go
    names: [diskSize]
---

# A workload's system disk fills up

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload](../../../../../systems/workload.yaml) | None | 3 | 3 | 9, critical | Observed | No |

The container's files, `/tmp` and the output of every command share one system disk. When it's full, commands lose their output, fail, or hang.

## Effect

The command that fills the disk can lose its output and still exit with status 0, or never return. With `run`, the caller and supervisor both wait for an exit event that the guest may fail to write. Later commands fail or hang as well. Even deleting the large file takes a command.

`/workspace` is on another disk and is intact, but commands can't read it. Severity is 3 because the workload needs repair, and nobody can run a command to repair it.

## Cause

The system disk holds 2 GiB, and it fills up from:

- **Files:** anything that a command writes to `/tmp`, or a program that it installs. This happened in a real workload on 2026-12-22, with a build that included `e376d8dd8`. The command lost its output and exited with status 0. The next command reported that the disk was full, and later ones hung. At `579dec05`, a command that filled `/tmp` in a real workload hadn't returned after 25 seconds, and the next three failed at once.
- **Output:** the guest keeps the output of every command on this disk and never deletes it. A test at `16c05a521` reproduced the failure with the real guest code and a file size limit in place of a full disk. The command exited with status 3, and the reader was still waiting for its exit status 8 seconds later.

Probability is 3 because the disk filled in use. How often it happens is unknown. The main process of `run` writes its output to the same disk, in `/run/job.events`, without a limit. This comes from reading the code.

## Prevention

None.

## Detection

Little. A later command can fail with `OCI runtime exec failed: runc did not terminate successfully: exit status 255`, which doesn't mention the disk. The command that filled the disk can look as if it worked, or never return.

## Handling

### What afakt does

Nothing. The guest ignores an error when it writes an exit status, and the reader keeps waiting for it. This comes from reading the code.

### What to do

Press Ctrl-C to leave an `exec`, or close the terminal window of a `shell`. If you need the workload's files, copy its folder before you go on. With `run`, a second Ctrl-C stops the wait and the command, and with `--rm` it deletes the workload too. If the workload no longer takes commands, `delete` still works, but it deletes `/workspace` too.

### Not built yet

The plan is that a command that runs out of space or loses its output or exit status gets an error, and that the workload still runs the next one. The guest should limit how much space a command's output takes and delete it when nobody can read it anymore.

On `main`, the guest does this for output already. It keeps at most 16 MiB for each running command, and only until the command ends. Lost output is an error there. This page describes [the older guest](../architecture/workloads/vm-images.md#in-the-first-iteration) that the commands still run.
