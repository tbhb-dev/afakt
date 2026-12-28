---
type: Fault
title: Something removes a workload's control socket
description: Commands for a running workload fail for about a second, until its supervisor makes the socket again.
x-afakt-id: 01mam1k405fsra5w457xnsdt5n
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T12:50:00Z"
x-afakt-fault-step: attach
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: recover
x-afakt-fault-severity: 1
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 3
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/provider_local_test.go#TestRestoreControlSocket"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/provider_local_test.go#TestControlSocketReports"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/socket.go
    names: [bind, listen, check, restore]
  - file: internal/adapter/outbound/vmprovider/lost.go
    names: [Booting]
---

# Something removes a workload's control socket

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Recover | 1 | 3 | 3 | Reproduced | Stand in |

Commands connect to a workload through a socket, which is a file. On macOS, it's in the user's folder for temporary files. On Linux, it's in `$XDG_RUNTIME_DIR/afakt`, or in `run` in afakt's state folder if there's no runtime directory. Something can delete it while the workload runs.

## Effect

For about a second, `exec` and `shell` refuse the workload. Commands that already run go on, but afakt can't send them a signal in the meantime. Severity is 1, because it's only a delay.

## Cause

macOS or a cleaning program deletes the socket or its folder. That happens from time to time, so probability is 3, a guess. Reproduced with a real workload on a Mac at `579dec05`. A test at `8b067635d` deletes the whole folder of the socket.

## Prevention

None.

## Detection

`exec` and `shell` say that the workload is `still booting: wait for it to start, then run the command again`, although it started long ago. The supervisor's log has a line with `fault=control-socket-removed` and `state=handling` once it finds the socket gone, and one with `state=ended` once it has made the socket again. A failed try doesn't add another line.

## Handling

### What afakt does

The supervisor looks for its socket once a second, and makes it and its folder again if they're missing. It keeps trying if that fails. `delete` works in the meantime too, because it can end the supervisor's process directly.

### What to do

Wait a second and try again. If the error stays, run `afakt workload view --local ID` to find the supervisor's log, and look for the last line with `fault=control-socket-removed`. A line with `state=handling` means that the socket isn't back yet. If the first try to make it failed, the line's `last_error` has the reason and the path. Each folder that afakt makes for the socket must belong to you and have mode `0700`. Once that's right, the supervisor makes the socket by itself.

### Not built yet

Nothing.
