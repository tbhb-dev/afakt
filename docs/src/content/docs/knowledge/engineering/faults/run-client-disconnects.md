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
  - test: "internal/modules/workloads/internal/cli/afakt/workload/run/run_test.go#TestRunStopOnInterruptWhileStreaming"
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
  - file: internal/modules/workloads/internal/cli/afakt/workload/run/run.go
    names: [execute, Run, stopWorkload]
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
  can-cause: [create-interrupted.md, workload-left-running.md]
---

# The run command loses its connection

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Stop | 4 | 4 | 16, critical | Reproduced | Stand in |

The terminal closes, something kills the caller, or its output pipe closes during `run`. The supervisor sees the end of the caller's lifetime pipe.

After a terminal hangup, an interrupt, or a failed write to a closed pipe, [`afakt-next workload run`](../../../manual/reference/commands/afakt/afakt-next-workload-run.1.md) sends a stop request to the server.

## Effect

The supervisor stops a main process that has started. Someone loses running work, so severity is 4. With `--rm` the supervisor deletes the workload and its files. Without it, the supervisor keeps the files once the command may have started, but the caller loses the remaining output and exit status.

The server keeps the `afakt-next` workload record. A signal that ends the client outright can leave the workload running.

## Cause

A connection to the terminal breaks or the caller crashes. A write to redirected output can also fail. People close terminals all the time, so probability is 4. It's the same for [a command from `exec`](client-disconnects.md). Stand-in tests close the lifetime pipe before the start, during it, and after it. They also interrupt the wait twice. The real workload checks in the original run change also ended the caller during boot and execution. The code also shows how the supervisor removes the disks on disconnect.

At `34d3ee340`, a stand-in test cancels `afakt-next` while it reads output and checks the stop request. Another test runs the built client with its output already closed, against a stand-in server, and checks the stop request. A closed pipe shows only at the next write, so a command that writes nothing more keeps running until it ends.

## Prevention

The supervisor starts the main process only when `run` asks for its output, and never once the lifetime pipe has closed.

## Detection

When the calling process goes away, it can't give the command's exit status. If copying output fails and the caller is still running, `run` returns 125 with `write the command's output` and the reason, and the supervisor stops the main process, while [`exec`](client-disconnects.md) would return 1 and leave its command running. A second interrupt returns 2 and gives the error `stopped waiting, so the workload stops its command`. In `list` and `view`, a kept workload is `exited`, or `lost` if the supervisor had to turn its virtual machine off. The supervisor's log then says `main process outlived its run command`.

An interrupted `afakt-next` returns 2 when it can still report a status. A failed or unconfirmed stop gives `warning: could not stop workload`.

## Handling

### What afakt does

Closing the terminal of `run -t` ends it with `SIGHUP`, as a rule. Should its read of the terminal fail first, it returns `stopped waiting, so the workload stops its command: read the terminal` with the reason. It doesn't send a signal then.

The supervisor discards the workload if the caller goes before the main process starts. If the caller goes after that, the command gets `SIGTERM` (or `SIGHUP` if it has a terminal), then `SIGKILL` after 10 seconds if it hasn't ended. What if the process is still starting? Then it gets its signal once it runs. After 40 seconds with a running command, or with a start that hangs, the supervisor turns the virtual machine off. Before that, the guest should save its disks.

A workload without `--rm` then loses everything that runs in it. If the guest couldn't save, it also loses what wasn't on its disks yet. `list` shows its exit status as `unknown`. The files stay, but afakt can't start the workload again.

If the main process reports an exit status, the supervisor records it and shuts down the virtual machine. With `--rm`, it also removes the workload's files. If the caller ends before the supervisor starts, [the partial folder can remain](create-interrupted.md) until the next `run` or agent launch on this computer.

Once `afakt-next` has the workload ID and first instance ID, it gives a separate stop request up to 10 seconds. `SIGKILL` can end the client before it sends the request. With `--rm`, the server has that wish since it created the workload, so it deletes the workload once the workload ends, also after the client has exited. A workload whose client `SIGKILL` ended runs until its command ends, or until somebody stops or deletes it.

### What to do

After a `kill -9`, `kill -HUP`, or `kill -QUIT` of `run -it`, the terminal is still in raw mode, so type `reset` there. Check `list --local` before starting the work again. Preserve the folder of a kept workload if it contains results. For work that must continue after a disconnect, use `create` with a main command and keep the workload ID.

For `afakt-next`, check `afakt-next workload list` before running the work again. If the workload is still running and you want to end its command, use `afakt-next workload stop ID` with the same socket.

### Not built yet

The plan has a command to read retained output and attach to a running command. Nobody has decided how to recover an exit status after automatic deletion.
