---
type: Fault
title: A workload's supervisor stops answering
description: The supervisor process is still there but doesn't respond, and new commands for its workload fail after 60 seconds.
x-afakt-id: 01mag18ve9fr484hqfdxk24c57
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T01:45:00Z"
x-afakt-fault-step: attach
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/stop_test.go#TestStopFallback"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/local/host_test.go#TestSilentWorkload"
    shows: stand-in
  - test: "internal/adapter/outbound/terminaltool/shell_test.go#TestShellLeave"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/guest.go
    names: [connect]
  - file: internal/adapter/outbound/vmprovider/stop.go
    names: [stop, end]
  - file: internal/guest/hostconn/exec.go
    names: [openTimeout, serveOutput]
  - file: internal/app/workload/shell.go
    names: [copyInput, killUnreachable]
---

# A workload's supervisor stops answering

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Fail | 4 | 2 | 8, critical | Reproduced | Stand in |

`exec`, `shell`, `run`, and `delete` connect to a workload through its supervisor. If that process hangs, the workload may still run, but nobody can get to it.

## Effect

`exec` and `shell` don't work for that workload. A supervisor that doesn't recover stays until someone deletes the workload. That ends everything that runs in it. Severity is 4 because people lose running work.

## Cause

A bug in the supervisor or the hypervisor library, or someone pausing the process. Probability is a guess, because nobody has seen it.

Reproduced at `00763aa28` by pausing the supervisor of a real workload, for a new `exec`, an open `shell`, and `delete`. Tests with stand-ins reproduced the silence and the forced stop, and what `run` and an agent launch do comes from reading the code.

## Prevention

None.

## Detection

A new `exec` or `shell` prints nothing for 60 seconds. Then it says `it's running and doesn't answer, so no command was started: try again later`. If only [the guest is silent](guest-stops-answering.md), the message is the same. Then the [supervisor's log](../architecture/workloads/command-path.md#find-the-workload) says `the guest doesn't answer: the workload keeps running`, which a supervisor that hangs can't write. A command that already runs doesn't end, and doesn't print anything. `list` still shows the workload as `running`.

## Handling

### What afakt does

The guest waits for its supervisor without a limit. But a command that starts right before a pause of more than a minute loses its output, and runs on. That comes from reading the code. After a shorter pause of the supervisor, commands and their output go on afterward. A new `exec` or `shell` fails after 60 seconds, and has started nothing. `delete` works: after a short wait, it ends the supervisor by force. An agent launch ends at its time limit of 5 minutes, and then the worker deletes the workload in the same way.

### What to do

Wait for a while first, because a supervisor that's only paused carries on by itself.

If it doesn't, you need `delete`. That ends everything that runs in the workload and removes its files, and you can't undo it. Leaving `run --rm` can remove them too, and leaving any other `run` stops its command if the supervisor recovers. If you need the files, [copy them](main-process-ends-first.md#what-to-do) before you do either.

Then leave the command that waits:

- **`exec`:** press Ctrl-C once.
- **`run` without `-t`:** press Ctrl-C twice.
- **`run -it`:** close its terminal, because Ctrl-C only goes to the workload.
- **An open `shell`:** press Ctrl-P and then Ctrl-Q. `shell` returns within a second and says that the command may still be running in the workload. A test with a stand-in shows that. Nobody has tried the keys with a paused supervisor of a real workload.

At the end, run `delete`.

### Not built yet

The plan has no time limit for a command that already runs, as for [a silent guest](guest-stops-answering.md#not-built-yet).
