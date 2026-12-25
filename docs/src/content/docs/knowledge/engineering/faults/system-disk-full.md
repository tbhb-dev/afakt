---
type: Fault
title: A workload's system disk fills up
description: Files in /tmp fill the guest's system disk, and commands stop working.
x-afakt-id: 01mafncnx8f4bb66cjj4fsg88h
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T01:45:00Z"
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

The container's files, `/tmp` and the output of running commands share one system disk. When it's full, commands lose their output or fail.

## Effect

The command that fills the disk can lose its output. `exec` then fails, also if the command itself worked. Later commands fail as well. A command can also run although `exec` reports that it couldn't start. Someone who then repeats it runs it twice.

`/workspace` is on another disk and is intact, but commands may not be able to read it. Severity is 3 because the workload needs repair, and that doesn't always work.

## Cause

The system disk holds 2 GiB, and it fills up from:

- **Files:** anything that a command writes to `/tmp`, or a program that it installs. This happened in a real workload on 2026-12-22.
- **Output,** but only a little: the guest keeps at most 16 MiB for each running command, and deletes it when the command ends.

At `2d340b6f4`, a command that filled `/tmp` in a real workload reached the end of the disk after 7 seconds. In two tries, it had printed something before, and `exec` returned its output and status. In four other tries, it hadn't. `exec` then failed after 8 seconds, with an error about lost output, and the next command failed at once. An earlier build once took 66 seconds for that error. An `rm` of the large file got an error too, and had deleted the file all the same. After that, the workload worked again.

Probability is 3 because the disk filled in use. How often it happens is unknown.

## Prevention

None.

## Detection

The command that fills the disk gets an error such as `I/O error`. If the guest lost some output, `exec` returns 1 with `the connection to the guest was lost, and the command may still be running`, although the workload goes on. A later command can fail with `runc did not terminate successfully: exit status 255`. That doesn't mention the disk. Another error is `no space left on device`. After either one, the command may have run anyway.

## Handling

### What afakt does

It never reports lost output as a success. It doesn't free the disk.

### What to do

If you need the workload's files, copy its folder before you go on.

To repair the workload, delete the large file with `afakt workload exec --local ID -- rm /tmp/FILE`. That can work even if you see an error, and `df /tmp` in the workload shows whether it did. For any other command that got an error, check what it did before you repeat it.

If nothing helps, `delete` still works. It deletes `/workspace` too.

### Not built yet

The plan is that the workload still runs the next command when its disk is full.
