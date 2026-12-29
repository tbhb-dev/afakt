---
type: Fault
title: A new release fails its trial
description: A program of a new release doesn't run as it has to, so afaktup stays on the old version.
x-afakt-id: 01maykq27kfnx97s67hfz0e6sk
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-28T15:20:32Z"
x-afakt-fault-step: try-release
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 1
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/installation/try_test.go#TestTryPrograms"
    shows: stand-in
  - test: "internal/adapter/outbound/installation/try_test.go#TestTryProgramsFailsWhenOutputStaysOpen"
    shows: stand-in
  - test: "internal/adapter/outbound/installation/try_test.go#TestTryCheck"
    shows: stand-in
  - test: "internal/adapter/outbound/installation/trial_internal_test.go#TestTryProgram"
    shows: stand-in
  - test: "internal/adapter/outbound/installation/trial_internal_test.go#TestTryProgramThatCannotStart"
    shows: stand-in
  - test: "internal/adapter/outbound/installation/trial_internal_test.go#TestTrialContextEndsAfterAMinute"
    shows: stand-in
  - test: "internal/adapter/outbound/installation/trial_internal_test.go#TestTryEndsProgram"
    shows: stand-in
  - test: "internal/cmd/afaktup/afaktup/releases_test.go#TestInstallAndUpdate"
    shows: stand-in
  - test: "internal/cmd/afaktup/afaktup/releases_test.go#TestInstallKeepsWhatWorks"
    shows: stand-in
  - test: "test/e2e/afaktup/update_test.go#TestBrokenReleases"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/updater.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/installation/trial.go
    names: [tryProgram, trialContext]
  - file: internal/adapter/outbound/installation/try.go
    names: [Try, tryPrograms, tryCheck, checked]
  - file: internal/app/update/install.go
    names: [move]
  - file: internal/app/update/update.go
    names: [try]
---

# A new release fails its trial

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Updater](../../../../../systems/updater.yaml) | Fail | 1 | 2 | 2 | Reproduced | Stand in |

Before `afaktup` moves to a new version, it runs each of its programs. Each program except `afaktup` has to answer `--version`, and the ones of afakt have to give the version of the release. The new `afaktup` has to run `check --json` and verify a release. A release that lacks a program has [a page of its own](release-incomplete.md).

## Effect

The command that failed its trial stays on the old version. `afakt` and `afaktup` move separately, so one can be new and the other old. On a first install, the one that failed isn't there. Severity is 1, because what worked before keeps working.

## Cause

- **A program can't start.** It's built for another system, or something that it needs to start is missing.
- **A program fails.** It exits with a status other than 0. For the new `afaktup`, only 100 passes, which says that an update is out.
- **A program runs longer than one minute.** `afaktup` then ends it. On Linux and macOS, it also ends the processes in its group. On Windows, they go on.
- **A program leaves a process that keeps its output open.** `afaktup` waits one second more, and then fails the trial, even if the program exited with 0. This doesn't fail the check of the new `afaktup`, which exits with 100.
- **A program gives another version, or an answer that `afaktup` can't read.**
- **A program on trial tries another one.** `afaktup` gives each program on trial the variable `AFAKTUP_TRIAL`, and refuses to start a trial when it finds that variable. If your shell has it, each install and update fails.

Reproduced at `f4a7102c8` on Linux with the command code of `afaktup`, a list and a registry on local servers, temporary home folders, and shell scripts in place of the programs. The scripts covered a missing interpreter and a file that isn't a program. Others exited with 1, slept for 90 seconds, or left a child in the group or outside it. The rest gave another version or a wrong answer of the new `afaktup`. One more run set the variable. Nobody has tried it on macOS or Windows, or seen it in use. Probability is 2, a guess.

## Prevention

A version gets its link only after its trial. The programs get one minute each, and the new `afaktup` works on a copy of the state, so it can't spoil the state of the old one. The test of the limit of one minute checks the deadline that the trial sets, not a program that runs for a minute.

## Detection

The command fails with status 1. Standard error names `install` or `update to` with the version, then the program and the reason. If both commands fail, both reasons follow each other in one line.

- **For a program other than `afaktup`:** `afakt of` or another program name with the version, then `try` and the path.
- **For the new `afaktup`:** `try afaktup check of` and the version.

The reason is one of these:

- **It can't start:** `fork/exec` with the path, then `no such file or directory` or `exec format error`. On Windows, the system's own message follows the path.
- **It fails:** `exit status` and the number, then the first 200 bytes of its error output in quotes.
- **It runs too long:** `context deadline exceeded (signal: killed)`.
- **A process keeps its output open:** `exec: WaitDelay expired before I/O complete`.
- **Another version:** `it gives another version`, followed by the answer.
- **An unreadable answer of `afaktup`:** `it didn't find and verify a release`, followed by the answer.
- **A trial inside a trial:** `a program on trial can't try another one`.

For another version and for a trial inside a trial, `try` and the path are missing before the reason.

Later, `afaktup update` says `tries again in` with the time, and repeats the reason. A check still says that an update is out. If a service fails during the check of the new `afaktup`, see [the release servers don't answer](release-services-unreachable.md).

## Handling

### What afakt does

It leaves the failed command on its old version. The other command can still move. `afaktup update` waits 10, 20, 40, and then every 60 minutes before it tries that release again. A newer release doesn't wait. A failed install waits for nothing.

When a process keeps the output open, `afaktup` doesn't end it. At `f4a7102c8`, such a process still ran after the command failed, both in the group of the program and outside it.

### What to do

1. For `a program on trial can't try another one`, remove `AFAKTUP_TRIAL` from the environment of your shell or service, and run the command again.
2. For an open output, look for a process that the program in the error started, and end it. That stops whatever it does.
3. Run `afaktup install` once. It tries the release again at once. This helps if the computer was too busy or short of memory.
4. If the trial still fails, keep the old version, and wait for the next release. Tell the maintainer of the releases the whole error.

### Not built yet

Nobody has decided whether `afaktup` should end the processes that a program on trial leaves behind, or name the variable `AFAKTUP_TRIAL` in its error.
