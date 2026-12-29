---
type: Fault
title: The user isn't signed in at the Mac's screen
description: macOS runs afakt's scheduled job only while its user is signed in at the screen.
x-afakt-id: 01mamy510kegav7yny0h7qzkn7
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T21:20:00Z"
x-afakt-fault-step: schedule-update
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-response: recover
x-afakt-fault-severity: 1
x-afakt-fault-probability: 4
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/driver/macos/service/launchd_darwin_test.go#TestNoSession"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/updater.yaml]
x-afakt-code:
  - file: internal/driver/macos/service/launchd_darwin.go
    names: [Enable, Enabled, Process, about]
---

# The user isn't signed in at the Mac's screen

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Updater](../../../../../systems/updater.yaml) | Recover | 1 | 4 | 4 | Reproduced | Stand in |

afakt can have macOS run one of its programs at an interval. The job belongs to the session of its user at the screen. A login over the network isn't enough, and neither is another user at the screen.

## Effect

The job doesn't run until the user signs in at the screen. Until then, afakt can't tell whether macOS knows the job. Severity is 1, because the job only starts later.

## Cause

Someone turns the job on over SSH or for an account that isn't at the screen, or the Mac restarts and waits at its login screen. It always happens on a Mac without a session at the screen, so probability is 4. Reproduced at `8837496ed` on a Mac with macOS 27.2.1, with another user at the screen. `afaktup service enable updater` creates such a job.

## Prevention

None.

## Detection

`afaktup service enable updater` ends with status 0, and standard error has the note `updater starts when you next sign in at the screen`.

The rest happens only in the code: `launchctl` ends with status 125, and a request for the job's state fails with `you aren't signed in at the screen, so your jobs don't run`. No command shows the state yet.

The program `afakt-watchdog` asks macOS for the server's process when [the server hangs](server-hangs.md). Without a session at the screen, it fails with `restart the server: you aren't signed in at the screen, so your jobs don't run`.

## Handling

### What afakt does

It writes the definition into `~/Library/LaunchAgents`. macOS loads the definitions there at the next login, and then the job starts. Nobody has tested that login.

### What to do

Sign in at the screen of the Mac as the user who ran `afaktup service enable updater`. To drop the job instead, run `afaktup service disable updater`, which also works without that session.

If the message comes from `afakt-watchdog`, the server hangs, and signing in doesn't restart it. Follow [the steps for a server that stops answering](server-hangs.md#what-to-do) instead.

### Not built yet

Nothing.
