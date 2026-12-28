---
type: Fault
title: Something removes a workload's control socket
description: Commands for a running workload fail for about a second, until its supervisor makes the socket again.
x-afakt-id: 01mam1k405fsra5w457xnsdt5n
x-afakt-fault-status: draft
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
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/socket.go
    names: [bind, listen]
  - file: internal/adapter/outbound/vmprovider/lost.go
    names: [Booting]
---

# Something removes a workload's control socket

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Recover | 1 | 3 | 3 | Reproduced | Stand in |

Commands connect to a workload through a socket, which is a file. On a Mac, it's in the folder for temporary files. On Linux, it's under `$XDG_RUNTIME_DIR/afakt/`. Without that variable, it's under `$XDG_STATE_HOME/afakt/run/`, and without both, under `~/.local/state/afakt/run/`. Something can delete it while the workload runs.

## Effect

For about a second, `exec` and `shell` refuse the workload. Commands that already run aren't affected. Severity is 1.

## Cause

macOS or a cleaning program empties the folder for temporary files, or something deletes the runtime directory on Linux. That happens from time to time, so probability is 3, a guess. Reproduced with a real workload at `579dec05`. A test at `8b067635d` deletes the whole folder of the socket.

## Prevention

None.

## Detection

`exec` and `shell` say that the workload is `still booting: wait for it to start, then run the command again`, although it started long ago. If the supervisor can't make the socket again, its log has `restore control socket`.

## Handling

### What afakt does

The supervisor looks for its socket once a second, and makes it and its folder again if they're missing. It keeps trying if that fails. `delete` works in the meantime too, because it can end the supervisor's process directly.

### What to do

Run the command again after a second. If the error stays, check that the folder of the sockets belongs to you and has mode `0700`. On a Mac, it's `afakt` in the folder that `getconf DARWIN_USER_TEMP_DIR` prints. On Linux, it's the folder above: `afakt` in the runtime directory, or otherwise `afakt/run`.

### Not built yet

Nothing.
