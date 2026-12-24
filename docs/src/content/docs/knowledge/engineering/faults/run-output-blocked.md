---
type: Fault
title: The reader of a command's output stalls
description: The program or file that receives the output of run or exec stops reading, and afakt never returns.
x-afakt-id: 01mahxtjgxefxrdkh37p61dhmm
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T03:25:38Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/output.go
    names: [readOutput]
  - file: internal/adapter/outbound/vmprovider/run.go
    names: [Follow]
  - file: internal/bootstrap/localworkload/local_darwin.go
    names: [wait]
  - file: internal/bootstrap/localworkload/exec.go
    names: [execute, interrupt]
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
  can-cause: [system-disk-full.md]
---

# The reader of a command's output stalls

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | None | 2 | 2 | 4 | Reproduced | No |

A destination for standard output or standard error of `run` or `exec` stops accepting bytes, but keeps the connection open.

## Effect

The caller waits for its output write and can't report the command's result. Severity is 2 because someone must unblock the destination. The guest continues writing its log, which can [fill the system disk](system-disk-full.md).

## Cause

A slow pipe reader or a stalled output file. Probability is 2, a guess. Reproduced for `exec` at `00763aa28` with a real workload and a pipe that nobody read. A reader that only paused for 12 seconds still got the whole output and the right status. For `run`, reading the code shows that the client writes each event before advancing its replay offset, and waits for the follower to finish.

## Prevention

None.

## Detection

The caller stops printing output and doesn't return, even if the command has ended.

## Handling

### What afakt does

It waits without a time limit for the output write. The signal handler of `run` can still send a signal or stop waiting on a second interrupt. After an interrupt, `exec` ends in about 5 seconds. It says that the command may still be running, even if the command ended long before.

### What to do

Let the output destination accept bytes again. If it won't, press Ctrl-C to leave `exec`, and look in the workload for what the command did. For `run`, interrupt it twice. That also stops the command, and with `--rm` it deletes the workload and its files. Copy out what you need first. Then check the workload's state before you repeat the command.

### Not built yet

Nobody has decided how to detect a stalled output destination. The code for the new connection to the guest makes a command wait once 16 MiB of its output are unread. No command uses it yet.
