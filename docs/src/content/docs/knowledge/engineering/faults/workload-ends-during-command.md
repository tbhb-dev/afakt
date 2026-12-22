---
type: Fault
title: A workload ends while a command is using it
description: The connection to a running command breaks, and exec returns the same status as a command that failed.
x-afakt-id: 01mafncytpfndv6rhs0ryf1s8a
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:27:03Z"
x-afakt-fault-area: workloads
x-afakt-fault-step: exec
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-disposition: fail
x-afakt-fault-severity: 3
x-afakt-fault-occurrence: 3
x-afakt-fault-detection: 2
x-afakt-fault-evidence: reproduced
x-afakt-fault-priority: medium
x-afakt-tests: []
x-afakt-code:
  - file: internal/cmdutil/exit.go
    names: [classify]
  - file: internal/adapter/outbound/vmprovider/guest_darwin.go
    names: [readOutput]
  - file: internal/adapter/outbound/vmprovider/lost_darwin.go
    names: [Adopt]
---

# A workload ends while a command is using it

| Area | Disposition | Priority | Severity | Occurrence | Detection | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Workloads | Fail | Medium | 3 | 3 | 2 | Reproduced | No |

Someone deletes a workload while a command runs in it, or its virtual machine ends for another reason. The command's result is then unknown.

## Effect

A script can act on a wrong answer. `exec` returns 1, and so do ordinary commands when they fail. In `exec ID -- grep -q done log`, 1 means that `grep` didn't find the text. It could also mean that the workload ended. Severity is 3 because someone has to look into it.

## Cause

A `delete` ends the virtual machine, and so does a [crash](supervisor-crash.md) or a [silent guest](guest-stops-answering.md). Reproduced with a stand-in guest. The occurrence score is a guess.

## Prevention

None.

## Detection

`exec` prints an error at once on standard error. `read length: EOF` doesn't say what ended, or whether the command finished.

## Handling

### What afakt does

`exec` fails with status 1 and doesn't try again. It never starts a new workload in place of the old one.

### What to do

Look at standard error before you trust a status of 1.

### Not built yet

The plan has separate exit statuses, 125 to 127, for failures of afakt itself.
