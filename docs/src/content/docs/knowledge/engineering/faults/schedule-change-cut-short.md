---
type: Fault
title: A change to the schedule is cut short
description: A change to a scheduled job ends the old run first, and doesn't get to the steps after that.
x-afakt-id: 01mamy5112eq1949q6135eeq35
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T21:20:00Z"
x-afakt-fault-step: schedule-update
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/driver/macos/service/launchd_darwin_test.go#TestAnyOrder"
    shows: stand-in
  - test: "internal/platform/osdrivers/service/systemd_linux_test.go#TestAnyOrder"
    shows: stand-in
  - test: "internal/platform/osdrivers/service/service_windows_test.go#TestAnyOrder"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/updater.yaml]
x-afakt-code:
  - file: internal/driver/macos/service/launchd_darwin.go
    names: [Enable, Disable, unload]
  - file: internal/platform/osdrivers/service/systemd_linux.go
    names: [Enable, Disable]
  - file: internal/platform/osdrivers/service/service_windows.go
    names: [Disable, enable]
---

# A change to the schedule is cut short

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Updater](../../../../../systems/updater.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

To change a scheduled job, afakt ends its old run first, and then writes and loads the new definition. Something can stop it before the last step. This applies to `launchd` on a Mac, `systemd` on Linux, and Task Scheduler on Windows.

On Linux and Windows, the drivers are part of the programs that replace the old ones, such as `afaktup-next`. Those refuse `service enable updater` until they take over, so nothing turns such a job on yet. The present `afaktup` has no driver for these systems.

## Effect

On a Mac, the old job has ended, and nothing runs until someone tries again or signs in the next time. Severity is 2, because the job stays off until a person acts.

A Linux timer stays stopped until someone tries again. If someone had enabled it before, it can also start at the next login. An interrupted removal can leave one of the job's two files behind.

Windows keeps the old task if the change stops before Task Scheduler takes the new one. Either task runs again at its next time, so the job goes on. The temporary file with the definition can remain.

## Cause

- Someone interrupts the command, or it crashes.
- On a Mac, the program is in the middle of a run and takes more than 10 seconds to end.
- `systemctl` or `schtasks.exe` fails at a step.
- [The disk is full](mac-disk-full.md), so afakt can't write the new definition.

The probability is a guess, because nobody has seen it in use. `afaktup service enable updater` and `afaktup service disable updater` change the job.

Interruption: reproduced at `8837496ed` with the real `launchd` of macOS 27.2.1. A signal ended the command while it waited for the old job. The job was off then, and the same call again turned it on. Slow end: the test uses a stand-in for `launchctl`. In the trial, `launchd` killed a program after 5 seconds when it ignored the request to end, and the change went on. Full disk: read in the code.

Linux and Windows: read in the code, and tried with stand-ins for `systemctl` and `schtasks.exe` that fail at one step. Nobody has interrupted a change with the real ones.

## Prevention

None.

## Detection

If the program takes too long, the error is `its last run hasn't ended after 10s: try again later`. On a full disk, it's the system's own error. If someone presses Control-C during the wait, the error ends in `end it: interrupt signal received`. A failed step on Linux shows its command, such as `systemctl --user restart`. A file that afakt can't write gives the system's own error. On Windows, look for `schtasks.exe /Create /TN` or `schtasks.exe /Run /TN`. After a crash, or if something ends the command by force, afakt doesn't report anything by itself, but the job's state says that it isn't on. No `afaktup` command shows that state yet. On a Mac, run `launchctl print gui/$(id -u)/dev.afakt.updater` to see it. For the job of `afaktup-next`, run `systemctl --user list-timers afakt-updater-next.timer` on Linux, or `schtasks /Query /TN \afakt\updater-next` on Windows.

## Handling

### What afakt does

It reports the error. On a Mac and on Linux, each old file stays until the new one replaces it in one step, so half a file can't remain. macOS loads the definition that's there at the next login, even if someone was turning the job off. Nobody has tested that login. On Windows, Task Scheduler keeps the old task until it takes the new one.

### What to do

If the disk is full, [free some space](mac-disk-full.md#what-to-do) first. If the program is still running, wait until it ends. Then run the same command again, `afaktup service enable updater` or `afaktup service disable updater`. It can finish from whatever state the first try left. On Linux and Windows, only `afaktup-next service disable updater` reaches these drivers today.

### Not built yet

Nobody has decided whether afakt should start the old job again after a failure.
