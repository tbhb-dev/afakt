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
x-afakt-relations:
  handled-by: [../../../../../systems/updater.yaml]
x-afakt-code:
  - file: internal/driver/service/service.go
    names: [Ours]
  - file: internal/driver/macos/service/launchd_darwin.go
    names: [Enable, Disable, definition]
  - file: internal/app/update/service.go
    names: [EnableUpdater, DisableUpdater]
---

# The service manager refuses the updater job

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Updater](../../../../../systems/updater.yaml) | Fail | 2 | 2 | 4 | Read in code | Stand in |

`afaktup service enable updater` writes a per-user service definition and registers it with the system's service manager. On a Mac, that file is `~/Library/LaunchAgents/dev.afakt.updater.plist`, registered through `launchctl`.

## Effect

Unattended updates aren't enabled, or `afaktup service disable updater` stops without deleting the file. Existing installations keep working when updated by hand. Severity is 2, because unattended updates stay off until a person removes the conflict or fixes the cause.

## Cause

- A file already exists at the definition's path without `afaktup`'s marker line (`Written by afaktup. Changes here are lost.`), for example because someone edited it by hand or another tool created it.
- On a Mac, the command path contains a control character, which `launchd` would cut off.
- On a Mac, `launchctl bootstrap` or `launchctl print` exits with a status other than 113 (unknown job) or 125 (not signed in at the screen).

The probability is a guess, read from the code. On Linux and Windows, `afaktup service enable updater` fails because those service drivers aren't connected yet.

## Prevention

`afaktup` checks for its marker line in the definition file before unloading, replacing, or deleting it. On a Mac, it also checks every command argument for control characters before unloading an existing job.

## Detection

| Condition | Error on standard error |
| --- | --- |
| Foreign definition file | Path followed by `afaktup didn't write this file, so it stays: delete it first` |
| Control character in a Mac command path | `a command argument has a control character` |
| `launchctl` refuses to load or inspect the job | Starts with `error: failure: enable the updater: enable updater:` followed by the `launchctl` command, exit status, and output |

## Handling

### What afakt does

If the definition lacks its marker line, `afaktup` leaves the file untouched and doesn't call the service manager. On a Mac, it also stops before unloading the old job or writing the definition when a command argument has a control character. If `launchctl` fails with another status, `afaktup` returns that error and its output.

### What to do

- If the file isn't `afaktup`'s, inspect it, move or delete it, and run `afaktup service enable updater` (or `disable updater`) again.
- If the path contains a control character on a Mac, install `afakt` under a home directory path without control characters.
- If `launchctl` refused the job, read the message after `launchctl bootstrap`, fix the cause, and run `afaktup service enable updater` again. If no user holds a screen session, see [The user isn't signed in at the Mac's screen](user-not-signed-in.md).

### Not built yet

Automatic scheduling drivers for Linux and Windows aren't connected to `afaktup service` yet.
