---
type: Fault
title: The reader of a command's output stalls
description: The program or file that receives the output of run or exec stops reading, and afakt never returns.
x-afakt-id: 01mahxtjgxefxrdkh37p61dhmm
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T01:45:00Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/supervisor/guesttest/attach_test.go#TestAttach"
    shows: stand-in
  - test: "internal/adapter/supervisor/guesttest/commands_test.go#TestCommands"
    shows: stand-in
  - test: "internal/modules/workloads/internal/cli/afakt/workload/run/signals_test.go#TestRunSecondSignal"
    shows: stand-in
x-afakt-code:
  - file: internal/adapter/control/client.go
    names: [Copy]
  - file: internal/adapter/outbound/vmprovider/run.go
    names: [Follow]
  - file: internal/app/workload/wait.go
    names: [wait]
  - file: internal/app/workload/exec.go
    names: [execute, interrupt]
  - file: internal/cmdutil/exit.go
    names: [Exit]
  - file: internal/modules/workloads/internal/cli/afakt/workload/logs/logs.go
    names: [readOnce]
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
---

# The reader of a command's output stalls

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | None | 2 | 2 | 4 | Reproduced | Stand in |

A destination for standard output or standard error of `run` or `exec` stops accepting bytes, but keeps the connection open.

## Effect

The caller waits for its output write and can't report the command's result. Severity is 2 because someone must unblock the destination, and then the rest of the output and the result still arrive. Once 8 to 16 MiB of its output are unread, the command in the workload has to wait too.

After the main process exits, the supervisor sends the remaining output before it stops the virtual machine, unless `run` ends first. A stalled reader can delay that.

## Cause

A slow pipe reader or a stalled output file. Probability is 2, a guess. Reproduced for `exec` at `00763aa28` with a real workload and a pipe that nobody read. A reader that only paused for 12 seconds still got the whole output and the right status. At `2d340b6f4`, a reader that paused for 5 seconds got all 30 MiB of an `exec`. What happens when standard error stalls comes from reading the code.

## Prevention

None.

## Detection

None. The caller stops printing output and doesn't return, even if the command has ended.

## Handling

### What afakt does

It waits without a time limit for the output write. An interrupt goes to the command:

- **`exec`** kills the command 3 seconds later, and ends after about 5 seconds in all. It says that the command may still be running, even if the command has ended.
- **`run`** goes on waiting until a second interrupt. Then it ends, and the workload stops the command.

Both print a message at the end. If standard error has stalled too, such as with `2>&1`, afakt hangs there. More interrupts then have no effect.

For `afakt-next workload run`, a stalled write also holds up the command, but it holds up no signal: a first Ctrl-C or `SIGTERM` still reaches the command, and a second one ends `run` with status 2. A stand-in test does that.

### What to do

Let the output destination accept bytes again. If it won't, you lose the rest of the output:

- **To leave `exec` and keep the command running,** end `afakt` with `kill -9`. The command [goes on without a reader](client-disconnects.md).
- **To leave `exec` and end the command,** press Ctrl-C.
- **To leave `run`,** save the files that you need first, as the next paragraphs say. Then press Ctrl-C twice. That stops the command, and with `--rm` it deletes the workload and its files. With `-t`, Ctrl-C goes to the program, so send `kill -INT` to `afakt` twice from another terminal.

How to save the files before you leave `run` depends on what `afakt workload list --local` shows:

- **`running`:** [take them out](../../../manual/guides/workloads/take-work-out.md) with `exec`. If `exec` refuses with `container_not_running`, the main process has already ended. Then go on as with `exited`.
- **`exited`, without `--rm`:** leave `run` first. The files stay, so [copy the disk](main-process-ends-first.md#what-to-do) after that.
- **`exited`, with `--rm`:** [copy the disk](main-process-ends-first.md#what-to-do) now, because leaving `run` deletes it. The virtual machine still runs then, so the newest files can be missing or incomplete.

If `afakt` still doesn't end after the interrupts, use `kill -9`. Before you repeat the command, check whether it still runs and what it did.

If `afakt-next` can't finish writing, use a second terminal to find the ID with `afakt-next workload list`. To end the workload, run `afakt-next workload stop ID` with the same socket.

### Not built yet

Nobody has decided how to detect a stalled output destination.
