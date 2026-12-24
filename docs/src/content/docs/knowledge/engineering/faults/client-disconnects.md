---
type: Fault
title: A running command loses its connection
description: The terminal closes or afakt is killed, and the command keeps running in the workload.
x-afakt-id: 01mafncqg5ffavp5d88ppb62v8
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:25:38Z"
x-afakt-fault-step: exec
x-afakt-fault-leads-to: cannot-stop
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 4
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
  can-cause: [system-disk-full.md]
x-afakt-code:
  - file: internal/bootstrap/localworkload/local_darwin.go
    names: [Exec]
  - file: internal/bootstrap/localworkload/exec.go
    names: [interrupt]
  - file: internal/guest/runtime/container_linux.go
    names: [Run, Signal]
  - file: internal/guest/runtime/exec_linux.go
    names: [Exec]
---

# A running command loses its connection

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | None | 2 | 4 | 8, critical | Reproduced | No |

A terminal closes, or something kills `afakt`, while a command from `exec` or `shell` is running. The command keeps running in the workload. That's on purpose, but afakt has no way back to it. The main process of a [disconnected run](run-client-disconnects.md) stops instead.

## Effect

Whoever started the command can't see the rest of its output or its exit status. It keeps using CPU and memory, and it can keep changing files. Someone who runs it again has two copies working on the same files. Its output still [fills the system disk](system-disk-full.md). Severity is 2 because someone has to find and end it.

## Cause

- **The terminal closes, or something kills `afakt` outright.** `exec` passes on only Ctrl-C and `SIGTERM`. `shell` passes on neither from outside the terminal.
- **The output has nowhere to go.** In `exec ID -- COMMAND | head`, `head` ends first, and then `afakt` ends on its next write.
- **Ctrl-C on a command that started others.** The signal goes to the first process only.

Probability is 4 because people close terminals all the time. Reproduced with the real guest code. The Ctrl-C case comes from reading the code.

## Prevention

`exec` passes on Ctrl-C and `SIGTERM`, and kills the command if it doesn't end within 3 seconds.

## Detection

None.

## Handling

### What afakt does

Nothing. The command keeps running.

### What to do

Run `afakt workload exec --local ID -- ps` to find the process, then end it the same way with `kill`. For long work, write the output to a file in `/workspace`.

### Not built yet

The plan has a way to list the commands in a workload and to stop one.
