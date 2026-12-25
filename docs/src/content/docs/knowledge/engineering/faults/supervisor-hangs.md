---
type: Fault
title: A workload's supervisor stops answering
description: The supervisor process is still there but doesn't respond, and new commands for its workload fail after 60 seconds.
x-afakt-id: 01mag18ve9fr484hqfdxk24c57
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T01:45:00Z"
x-afakt-fault-step: attach
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/stop_test.go#TestStopFallback"
    shows: stand-in
  - test: "internal/bootstrap/localworkload/local_darwin_test.go#TestSilentWorkload"
    shows: stand-in
  - test: "internal/bootstrap/localworkload/shell_darwin_test.go#TestShellLeave"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/provider.go
    names: [stop, connect]
  - file: internal/adapter/outbound/vmprovider/stop.go
    names: [end, Discard]
  - file: internal/guest/hostconn/exec.go
    names: [openTimeout, serveOutput]
  - file: internal/bootstrap/localworkload/shell_darwin.go
    names: [copyInput, killUnreachable]
---

# A workload's supervisor stops answering

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | None | 2 | 2 | 4 | Reproduced | Stand in |

`exec`, `shell`, `run`, and `delete` connect to a workload through its supervisor. If that process hangs, the workload may still run, but nobody can get to it.

## Effect

`exec` and `shell` don't work for that workload. For a worker's workload whose create failed, the virtual machine also keeps its memory, and its record stays `terminating`. Severity is 2 because work stops and needs a person.

## Cause

A bug in the supervisor or the hypervisor library, or someone pausing the process. Nobody has seen it, so probability is a guess. Reproduced at `00763aa28` by pausing the supervisor of a real workload, for a new `exec`, an open `shell`, and `delete`. That `run` keeps waiting comes from reading the code. Tests with stand-ins reproduced the failed cleanup and the forced stop.

## Prevention

None.

## Detection

A new `exec` or `shell` prints nothing for 60 seconds. Then it says `it's running and doesn't answer, so no command was started: try again later`, as for [a silent guest](guest-stops-answering.md). A command that already runs doesn't end, and doesn't print anything. `list` still shows the workload as `running`. For a worker's workload, the log says `destroy failed: cleanup will retry`.

## Handling

### What afakt does

The guest waits for its supervisor without a limit. But a command that starts right before a pause of more than a minute loses its output, and runs on. That comes from reading the code. After a shorter pause of the supervisor, commands and their output go on afterward. A new `exec` or `shell` fails after 60 seconds, and has started nothing. `delete` works: after a short wait, it ends the supervisor by force. The cleanup of a worker's failed create doesn't use force, so it tries again without end.

### What to do

To leave the command, press Ctrl-C once, or twice for `run`. An open `shell` passes Ctrl-C to the workload, so press Ctrl-P and then Ctrl-Q instead. `shell` then returns within a second and says that the command may still be running in the workload. A test with a stand-in shows that. Nobody has tried the keys with a paused supervisor of a real workload. Then run `delete`. `delete` removes the workload's files, so copy its folder first if you need them. Leaving `run --rm` can delete them too, so copy the folder before you press Ctrl-C. For a worker's workload, end its `afakt-workload` process by hand.

### Not built yet

The plan has no time limit for a command that already runs, as for [a silent guest](guest-stops-answering.md#not-built-yet). For a cleanup, the plan is that the worker [ends the supervisor by force](../architecture/workloads/supervision.md#dead-processes) if it doesn't answer within a second.
