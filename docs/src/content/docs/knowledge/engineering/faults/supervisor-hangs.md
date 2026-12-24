---
type: Fault
title: A workload's supervisor stops answering
description: The supervisor process is still there but doesn't respond, so commands for its workload wait.
x-afakt-id: 01mag18ve9fr484hqfdxk24c57
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T08:56:03Z"
x-afakt-fault-step: attach
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/stop_test.go#TestStopFallback"
    shows: stand-in
  - test: "internal/guest/rpc/session_test.go#TestPausedSupervisor"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/provider.go
    names: [stop, connect]
  - file: internal/adapter/outbound/vmprovider/stop.go
    names: [end, Discard]
  - file: internal/guest/rpc/session.go
    names: [New]
  - file: internal/guest/hostconn/exec.go
    names: [openTimeout, serveOutput]
---

# A workload's supervisor stops answering

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | None | 2 | 2 | 4 | Read in code | Stand in |

`exec`, `shell`, `run`, and `delete` connect to a workload through its supervisor. If that process hangs, the workload may still run, but nobody can get to it.

## Effect

`exec` and `shell` don't work for that workload. For a worker's workload whose create failed, the virtual machine also keeps its memory, and its record stays `terminating`. Severity is 2 because work stops and needs a person.

## Cause

A bug in the supervisor or the hypervisor library, or someone pausing the process. Nobody has seen it, so probability is a guess. That `exec` has no time limit here comes from reading the code. The `run` follower also connects without a caller cancellation deadline. A second interrupt stops the wait. Tests with stand-ins reproduced the failed cleanup and the forced stop.

## Prevention

None.

## Detection

None. The command doesn't end, and doesn't print anything. `list` still shows the workload as `running`. For a worker's workload, the log says `destroy failed: cleanup will retry`.

## Handling

### What afakt does

The guest waits for its supervisor without a limit, but a blocked write fails after an hour. With the [new kind of connection](guest-connection-breaks.md), which no command uses yet, a write has no limit either. But a command that starts right before a pause of more than a minute loses its output, and runs on. That comes from reading the code. After a shorter pause of the supervisor, commands and their output go on afterward. `exec` waits without a limit too. `delete` works: after a short wait, it ends the supervisor by force. The cleanup of a worker's failed create doesn't use force, so it tries again without end.

### What to do

To leave the command, press Ctrl-C once, or twice for `run`. Then run `delete`. `delete` removes the workload's files, so copy its folder first if you need them. Leaving `run --rm` can delete them too, so copy the folder before you press Ctrl-C. For a worker's workload, end its `afakt-workload` process by hand.

### Not built yet

The plan has a time limit for `exec`. Nobody has decided whether a worker's cleanup should use force.
