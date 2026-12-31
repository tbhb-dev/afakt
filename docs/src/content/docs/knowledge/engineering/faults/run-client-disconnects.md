---
type: Fault
title: The run command loses its connection
description: The caller goes away, and the supervisor stops the main process of the new workload.
x-afakt-id: 01mahxmpx9fm6axfr3h86hqga4
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T01:45:00Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: stop
x-afakt-fault-severity: 4
x-afakt-fault-probability: 4
x-afakt-fault-criticality: 16
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/main_test.go#TestDisconnect"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/main_test.go#TestAbandonedRun"
    shows: stand-in
  - test: "internal/adapter/supervisor/guesttest/attach_test.go#TestClientLeavesStart"
    shows: stand-in
  - test: "internal/app/workload/wait_test.go#TestWait"
    shows: stand-in
  - test: "internal/adapter/outbound/terminaltool/attend_test.go#TestRunRestoresTerminal"
    shows: stand-in
  - test: "internal/modules/workloads/internal/cli/afakt/workload/run/signals_test.go#TestRunTerminalGone"
    shows: stand-in
  - test: "internal/modules/workloads/internal/cli/afakt/workload/run/run_test.go#TestRunLostServerAsksNoStop"
    shows: stand-in
  - test: "internal/modules/workloads/internal/store/attendance_test.go#TestAbandonedInstanceStops"
    shows: stand-in
  - test: "cmd/afakt-next/process_test.go#TestClosedOutputStopsWorkload"
    shows: stand-in
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/main.go
    names: [attach, abandon, insist, sender]
  - file: internal/adapter/outbound/vmprovider/serve.go
    names: [Serve]
  - file: internal/app/workload/start.go
    names: [Run]
  - file: internal/app/workload/wait.go
    names: [wait]
  - file: internal/modules/workloads/internal/cli/afakt/workload/run/attend.go
    names: [wait, alive, unwritten]
  - file: internal/modules/workloads/internal/app/attendance.go
    names: [StopAbandoned, WatchClients]
  - file: internal/modules/workloads/internal/domain/attendance.go
    names: [Look]
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
  can-cause: [create-interrupted.md, workload-left-running.md]
---

# The run command loses its connection

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Stop | 4 | 4 | 16, critical | Reproduced | Stand in |

The terminal closes, something kills the caller, or its output pipe closes during `run`. The supervisor sees the end of the caller's lifetime pipe.

[`afakt-next workload run`](../../../manual/reference/commands/afakt/afakt-next-workload-run.1.md) sends a stop request only after a failed write of its output, for example into a closed pipe. When its terminal closes, something kills it, or it loses the server, the server stops the workload once it has heard nothing from it for 30 seconds. A `run` that's suspended, such as with Ctrl-Z, is silent too.

## Effect

The supervisor stops a main process that has started. Someone loses running work, so severity is 4. With `--rm` the supervisor deletes the workload and its files. Without it, the supervisor keeps the files once the command may have started, but the caller loses the remaining output and exit status.

The server keeps the `afakt-next` workload record and the files. It sends `TERM`, and `KILL` 10 seconds later, so without its client a command runs for up to 40 seconds more. A client that's only cut off or suspended for more than 30 seconds loses its command the same way.

## Cause

A connection to the terminal breaks or the caller crashes. A write to redirected output can also fail. People close terminals all the time, so probability is 4. It's the same for [a command from `exec`](client-disconnects.md). Stand-in tests close the lifetime pipe before the start, during it, and after it. They also interrupt the wait twice. The real workload checks in the original run change also ended the caller during boot and execution. The code also shows how the supervisor removes the disks on disconnect.

One test runs the built client with its output already closed, against a stand-in server, and checks the stop request. The client learns of a closed pipe only at the next write, so a command that writes nothing more keeps running until it ends.

On 2026-12-31, a real workload behind `afakt-server-next` ran `sleep 600`. After `kill -9` of the client, the server stopped it 31 seconds later, and the instance ended 11 seconds after that. After `kill -HUP`, the stop came 29 seconds later, and the end 10 seconds after it. A detached `create` was still running after 75 seconds. In another trial, the relay between the client and the server stopped for 15 seconds during a run. The command went on, its output arrived once, and `run` returned the command's status. Nobody has tried a lost network between two computers, a suspended client, or a sleeping computer.

## Prevention

The supervisor starts the main process only when `run` asks for its output, and never once the lifetime pipe has closed.

## Detection

When the calling process goes away, it can't give the command's exit status. If copying output fails and the caller is still running, `run` returns 125 with `write the command's output` and the reason, and the supervisor stops the main process, while [`exec`](client-disconnects.md) would return 1 and leave its command running. A second interrupt returns 2 and gives the error `stopped waiting, so the workload stops its command`. In `list` and `view`, a kept workload is `exited`, or `lost` if the supervisor had to turn its virtual machine off. The supervisor's log then says `main process outlived its run command`.

The server's log says `the client of an instance is gone, so it stops`. When a read of the output or the state doesn't get a reply, `run` sends it again for about 30 seconds. After that, it has lost the server and prints a warning with the workload's ID and the words `once it has heard nothing from run for 30 seconds`, and returns 125. A failed or unconfirmed stop gives `warning: could not stop workload`.

## Handling

### What afakt does

Closing the terminal of `run -t` ends it with `SIGHUP`, as a rule. Should its read of the terminal fail first, it returns `stopped waiting, so the workload stops its command: read the terminal` with the reason. It doesn't send a signal then.

The supervisor discards the workload if the caller goes before the main process starts. If the caller goes after that, the command gets `SIGTERM` (or `SIGHUP` if it has a terminal), then `SIGKILL` after 10 seconds if it hasn't ended. What if the process is still starting? Then it gets its signal once it runs. After 40 seconds with a running command, or with a start that hangs, the supervisor turns the virtual machine off. Before that, the guest should save its disks.

A workload without `--rm` then loses everything that runs in it. If the guest couldn't save, it also loses what wasn't on its disks yet. `list` shows its exit status as `unknown`. The files stay, but afakt can't start the workload again.

If the main process reports an exit status, the supervisor records it and shuts down the virtual machine. With `--rm`, it also removes the workload's files. If the caller ends before the supervisor starts, [the partial folder can remain](create-interrupted.md) until the next `run` or agent launch on this computer.

A `run` of `afakt-next` asks the server for the state of its instance every 5 seconds, also while nobody reads its output. The server counts the silence only while it has a connection to the worker, and starts anew after a restart of the server and after its computer slept. The server never stops a `create` this way.

### What to do

After a `kill -9`, `kill -HUP`, or `kill -QUIT` of `run -it`, the terminal is still in raw mode, so type `reset` there. Check `list --local` before starting the work again. Preserve the folder of a kept workload if it contains results. For work that must continue after a disconnect, use `create` with a main command and keep the workload ID.

For `afakt-next`, check `afakt-next workload list` before running the work again. If the workload is still running and you want to end its command, use `afakt-next workload stop ID` with the same socket.

### Not built yet

The plan has a command to read retained output and attach to a running command. Nobody has decided how to recover an exit status after automatic deletion.
