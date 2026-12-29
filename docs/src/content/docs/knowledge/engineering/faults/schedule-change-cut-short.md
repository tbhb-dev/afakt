---
type: Fault
title: A change to the schedule is cut short
description: afakt ends a scheduled job before it loads the new definition, and doesn't get to the second step.
x-afakt-id: 01mamy5112eq1949q6135eeq35
x-afakt-fault-status: approved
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
x-afakt-relations:
  handled-by: [../../../../../systems/updater.yaml]
x-afakt-code:
  - file: internal/driver/macos/service/launchd_darwin.go
    names: [Enable, Disable, unload]
---

# A change to the schedule is cut short

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Updater](../../../../../systems/updater.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

On a Mac, `launchd` can't replace a job. afakt ends the old one first, and waits until it's gone. Only then it can load the new definition. Something can stop it before the last step.

## Effect

The old job has ended, and nothing runs until someone tries again or signs in the next time. Severity is 2, because the job stays off until a person acts.

## Cause

- Someone interrupts the command, or it crashes.
- The program is in the middle of a run and takes more than 10 seconds to end.
- [The disk is full](mac-disk-full.md), so afakt can't write the new definition.

The probability is a guess, because nobody has seen it in use. `afaktup service enable updater` and `afaktup service disable updater` change the job.

Interruption: reproduced at `8837496ed` with the real `launchd` of macOS 27.2.1. A signal ended the command while it waited for the old job. The job was off then, and the same call again turned it on. Slow end: the test uses a stand-in for `launchctl`. In the trial, `launchd` killed a program after 5 seconds when it ignored the request to end, and the change went on. Full disk: read in the code.

## Prevention

None.

## Detection

If the program takes too long, the error is `its last run hasn't ended after 10s: try again later`. On a full disk, it's the system's own error. If someone presses Control-C during the wait, the error ends in `end it: interrupt signal received`. After a crash, or if something ends the command by force, afakt doesn't report anything by itself, but the job's state says that it isn't on. No `afaktup` command shows that state yet. On a Mac, run `launchctl print gui/$(id -u)/dev.afakt.updater` to see it.

## Handling

### What afakt does

It reports the error. The old definition stays until the new one replaces it in one step, so half a file can't remain. macOS loads the definition that's there at the next login, even if someone was turning the job off. Nobody has tested that login.

### What to do

If the disk is full, [free some space](mac-disk-full.md#what-to-do) first. If the program is still running, wait until it ends. Then run the same command again, `afaktup service enable updater` or `afaktup service disable updater`. It can finish from whatever state the first try left.

### Not built yet

Nobody has decided whether afakt should load the old definition again after a failure.
