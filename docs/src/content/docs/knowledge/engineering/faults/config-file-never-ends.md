---
type: Fault
title: A configuration file never ends
description: A configuration file is a pipe whose end never arrives, and afakt waits for it without a limit. Some commands don't end at Ctrl-C.
x-afakt-id: 01maymbndvf8g9hnjgtg1skrsy
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-28T15:30:00Z"
x-afakt-fault-step: config
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/app/workload/exec_internal_test.go#TestInterruptedBeforeStart"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/afakt.yaml]
x-afakt-code:
  - file: internal/config/config.go
    names: [files, host, read]
  - file: internal/config/folders.go
    names: [Local]
  - file: internal/config/repository.go
    names: [repository, checkout]
  - file: internal/app/workload/exec.go
    names: [enter]
  - file: internal/app/workload/start.go
    names: [Run, create]
---

# A configuration file never ends

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [afakt](../../../../../systems/afakt.yaml) | None | 2 | 2 | 4 | Reproduced | Stand in |

`afakt` reads each of its [configuration files](../../../manual/reference/commands/afakt/afakt.toml.5.md) to its end before it does anything else. A pipe that nobody writes to, or that its writer never closes, has no end.

## Effect

The command waits and does nothing. A workload that runs already goes on, but `exec` and `shell` don't reach it. A server or a worker doesn't start. Severity is 2, because people lose only time, and someone has to end the command and fix the file.

## Cause

The file in `AFAKT_CONFIG`, or one of the files that `afakt` looks for, is a pipe.

There's no limit for the wait. `afakt` reads a file whole, in one call that has no deadline and goes on after you cancel the command.

Reproduced on Linux at `f4a7102c8` with the real program and temporary folders, with a pipe in `AFAKT_CONFIG`. After 60 seconds, the workload commands still waited. The trials with the pipe as the user's file, and with `server start` and `worker start`, stopped after some seconds. A writer that sent one line each second and never closed the pipe had the same result for `exec` and `run`.

Reading the code suggests the same wait for a file system that stops answering. With `/dev/zero` as a configuration file, the read would fill the memory too.

Probability is 2, a guess.

## Prevention

None. While you set `AFAKT_STORAGE_ASSETS`, a workload command without `--llm-profile` doesn't read any configuration file. The exception is a workload from afakt's private image, because the command gets it through the server. That comes from reading the code.

## Detection

None. The command is silent, and it doesn't return.

## Handling

### What afakt does

It waits without a time limit. What ends the command depends on the command:

| Command | Ctrl-C or `SIGTERM` | `SIGHUP`, as when the terminal closes |
| --- | --- | --- |
| `exec`, `shell` | Ends it with status 2 | Ends it |
| `create` without `--repo`, `list`, `view`, `delete`, `server start`, `worker start` | No effect | Ends it |
| `create --repo`, and `run` with or without `--rm` | No effect | No effect |

`exec` and `shell` then say `error: interrupted: no command was started in the workload`. For `shell`, the trial covered only `Ctrl+C`, and the rest of its row comes from reading the code. That's also true for `create --repo`.

A script or a service manager that sends `SIGTERM` can't end the other commands that way, and a `run` whose terminal you close goes on waiting.

### What to do

1. Press `Ctrl+C`. If the command goes on, press `Ctrl+\`. In the trials, that ended `run` and `create` with status 2 and a long list of their internal state. From another terminal, `kill -9` with its process number ends it too. A command that waited from its start hasn't changed anything yet, and you can end it without any loss.
2. Find the pipe. Run `ls -lL` on the file in `AFAKT_CONFIG`. Without that variable, run it on each [file that `afakt` reads](../../../manual/reference/commands/afakt/afakt.toml.5.md), for the system, the user, and the repository. The line of a pipe starts with `p`.
3. Put a regular file in its place, remove it, or unset `AFAKT_CONFIG`. Then run the command again.

### Not built yet

Nobody has decided how long `afakt` should wait, or how to make each command end at Ctrl-C.
