---
type: Fault
title: The user isn't signed in
description: macOS, and Linux without lingering, run afakt's scheduled job only while its user is signed in.
x-afakt-id: 01mamy510kegav7yny0h7qzkn7
x-afakt-fault-status: draft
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
  - test: "internal/platform/osdrivers/service/systemd_linux_test.go#TestNoLinger"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/updater.yaml]
x-afakt-code:
  - file: internal/driver/macos/service/launchd_darwin.go
    names: [Enable, Enabled, Process, about]
  - file: internal/platform/osdrivers/service/systemd_linux.go
    names: [Enable, system, linger]
  - file: internal/platform/osdrivers/service/service_windows.go
    names: [definition]
---

# The user isn't signed in

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Updater](../../../../../systems/updater.yaml) | Recover | 1 | 4 | 4 | Reproduced | Stand in |

afakt can have the system run one of its programs at an interval. Each system sets its own condition:

- **macOS:** the job belongs to the session of its user at the screen. A login over the network isn't enough, and neither is another user at the screen.
- **Linux:** the timer belongs to the user's `systemd` manager. That manager runs during a session of the user, also one over the network. With lingering, it doesn't need a session.
- **Windows:** the task doesn't need a session. Task Scheduler runs it without a stored password.

On Linux and Windows, the drivers are part of the programs that replace the old ones, such as `afaktup-next`. Those refuse `service enable updater` until they take over, so nothing turns such a job on yet.

## Effect

On a Mac, the job doesn't run until the user signs in at the screen. Until then, afakt can't tell whether macOS knows the job. On Linux without lingering, the job stops when the user signs out, and runs again after the next login. Severity is 1, because the job only runs later.

## Cause

Someone turns the job on over SSH or for an account that isn't at the screen, or the Mac restarts and waits at its login screen. It always happens on a Mac without a session at the screen, so probability is 4. Reproduced at `8837496ed` on a Mac with macOS 27.2.1, with another user at the screen. `afaktup service enable updater` creates such a job.

On Linux, someone enables the job for a user without lingering, which is the usual default on a server. Someone without a user manager, such as after `su`, can't change the job at all. This comes from reading the code. A test with a stand-in shows the note about lingering.

On Windows, this condition doesn't stop the job. That comes from reading the code. Nobody has watched a task run after its user signed out.

## Prevention

None.

## Detection

`afaktup service enable updater` ends with status 0, and standard error has the note `updater starts when you next sign in at the screen`.

The rest happens only in the code: `launchctl` ends with status 125, and a request for the job's state fails with `you aren't signed in at the screen, so your jobs don't run`. No command shows the state yet.

A Linux user without lingering can turn the job on. A note then says that it `stops at logout. To keep it scheduled, run loginctl enable-linger`. If afakt can't ask about lingering, the note starts with `couldn't check whether`. Without a user manager, both commands for the job fail with `can't reach systemd's user manager: sign in or enable lingering`.

The program `afakt-watchdog` asks macOS for the server's process when [the server hangs](server-hangs.md). Without a session at the screen, it fails with `restart the server: you aren't signed in at the screen, so your jobs don't run`.

## Handling

### What afakt does

It writes the definition into `~/Library/LaunchAgents`. macOS loads the definitions there at the next login, and then the job starts. Nobody has tested that login.

On Linux, it enables the timer in the user's manager and reports what it found about lingering. It never changes lingering. On Windows, it has nothing to do.

### What to do

Sign in at the screen of the Mac as the user who ran `afaktup service enable updater`. To drop the job instead, run `afaktup service disable updater`, which also works without that session.

On Linux, run `loginctl enable-linger`. Add `sudo` if it asks. If `afaktup` couldn't reach the user manager at all, first sign in as that user, over SSH or at the computer, and then repeat the command that failed.

If the message comes from `afakt-watchdog`, the server hangs, and signing in doesn't restart it. Follow [the steps for a server that stops answering](server-hangs.md#what-to-do) instead.

### Not built yet

Nothing.
