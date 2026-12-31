---
type: Fault
title: The service manager refuses the updater job
description: afaktup stops when a service definition isn't its own or the service manager refuses to load it.
x-afakt-id: 01mar0kqahf8mafghf5kes9ezy
x-afakt-fault-status: draft
generated:
  by: agent:antigravity
  at: "2026-12-26T01:48:00Z"
x-afakt-fault-step: schedule-update
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/driver/service/service_test.go#TestOurs"
    shows: stand-in
  - test: "internal/driver/macos/service/launchd_darwin_test.go#TestForeignAgentStays"
    shows: stand-in
  - test: "internal/platform/osdrivers/service/systemd_linux_test.go#TestForeignUnitStays"
    shows: stand-in
  - test: "internal/platform/osdrivers/service/service_windows_test.go#TestForeignTaskStays"
    shows: stand-in
  - test: "internal/platform/osdrivers/service/service_windows_test.go#TestRefusedChange"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/updater.yaml]
x-afakt-code:
  - file: internal/driver/service/service.go
    names: [Ours]
  - file: internal/driver/macos/service/launchd_darwin.go
    names: [Enable, Disable, definition]
  - file: internal/app/update/service.go
    names: [EnableUpdater, DisableUpdater]
  - file: internal/platform/osdrivers/service/systemd_linux.go
    names: [Enable, Disable, paths, checkUnit, system]
  - file: internal/platform/osdrivers/service/service_windows.go
    names: [Disable, enable, ours, change]
---

# The service manager refuses the updater job

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Updater](../../../../../systems/updater.yaml) | Fail | 2 | 2 | 4 | Read in code | Stand in |

`afaktup service enable updater` writes a per-user service definition and registers it with the system's service manager. On a Mac, that file is `~/Library/LaunchAgents/dev.afakt.updater.plist`, registered through `launchctl`. `afaktup service disable updater` unloads the job and deletes the file.

Linux and Windows get their drivers with the programs that replace the old ones, such as `afaktup-next`. There, the job is `updater-next`: the units `afakt-updater-next.service` and `afakt-updater-next.timer` for `systemd`, or the task `\afakt\updater-next` in Task Scheduler. That doesn't work yet. Until the new programs take over, they refuse `service enable updater`, so the one command that a person can run against either of these two drivers is `service disable updater`.

## Effect

Unattended updates aren't enabled, or `afaktup service disable updater` stops without deleting the file. An existing installation still works, and a person can update it by hand at any time. That takes one command. Severity is 2, because unattended updates stay off until a person removes the conflict or fixes the cause.

## Cause

- A file already exists at the definition's path without `afaktup`'s marker line (`Written by afaktup. Changes here are lost.`), for example because someone edited it by hand or another tool created it.
- On a Mac, `launchctl bootstrap` or `launchctl print` exits with a status other than 113 (unknown job) or 125 (not signed in at the screen).
- On Linux, a unit at the job's path lacks the marker or isn't a regular file, or `systemd` isn't running, such as in some containers and in the Windows Subsystem for Linux (WSL) without it.
- On Windows, the task's description lacks the marker, `schtasks.exe` fails, or Windows doesn't let a process without elevation create or delete the task.

The probability is a guess, read from the code. The present `afaktup` has no driver for Linux and Windows: there, `disable` fails, and `enable` fails for the same reason after an installation. Before an installation, `enable` says that `afakt` isn't installed.

## Prevention

`afaktup` checks for its marker line in the definition file before unloading, replacing, or deleting it.

## Detection

| Condition | Error on standard error |
| --- | --- |
| Foreign definition file | Path followed by `afaktup didn't write this file, so it stays: delete it first` |
| `enable`: `launchctl` refuses to load the job | Starts with `error: failure: enable updater: /bin/launchctl bootstrap` |
| `enable`: `launchctl` refuses to inspect the job | Starts with `error: failure: enable updater: /bin/launchctl print` |
| `disable`: `launchctl` refuses to inspect the job | Starts with `error: failure: disable updater: /bin/launchctl print` |

The `launchctl` messages go on with the arguments, the exit status, and the output.

A foreign unit on Linux gives the same message as a foreign file. If a unit isn't a regular file, the error has its path and `invalid argument`. Without `systemd`, it starts with `systemd unavailable`. Look for `systemctl --user` in any other failure.

For a foreign task on Windows, the message is `afaktup didn't write this task, so it stays: delete it first`. Any other failure shows the `schtasks.exe` command with its exit status. The output that follows uses the system's language. Windows can refuse a process that isn't elevated. After a refused creation or removal, such a process adds `try it in an administrator's terminal`.

## Handling

### What afakt does

If the definition lacks its marker line, `afaktup` leaves it untouched and doesn't change anything in the service manager. If `launchctl`, `systemctl`, or `schtasks.exe` fails, `afaktup` returns that error and its output.

### What to do

- If the file isn't `afaktup`'s, inspect it, move or delete it, and repeat the command that failed: `afaktup service enable updater` or `afaktup service disable updater`.
- If `launchctl` refused, read the end of the message, fix the cause, and repeat the command that failed: `afaktup service enable updater` or `afaktup service disable updater`. If no user holds a screen session, see [The user isn't signed in](user-not-signed-in.md).
- If the task isn't `afaktup`'s, look at it in Task Scheduler, delete it there if it may go, and repeat the command.
- If the message ends with the advice about an administrator's terminal, run the command there. Nobody has tried whether an ordinary terminal then sees that task.
- Without `systemd`, turn it on as the message says, or update by hand.

### Not built yet

The programs that replace the old ones don't turn the job on yet. Nobody has tried the driver for Windows with an account that isn't an administrator's.
