---
type: Fault
title: A program's version goes away while it runs
description: Something removes or moves the installed version that a program started from.
x-afakt-id: 01mamxr85ne78tq7vtpszd5jwq
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T21:01:45Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 1
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "test/e2e/bundle/programs_test.go#TestStartWhileVersionsChange"
    shows: stand-in
  - test: "test/e2e/bundle/programs_test.go#TestProgramsHoldTheirVersion"
    shows: stand-in
  - test: "internal/adapter/outbound/installation/installation_test.go#TestCleanKeepsWhatIsUsed"
    shows: stand-in
  - test: "internal/support/program/program_internal_test.go#TestHoldRefusesDuringCleanup"
    shows: stand-in
  - test: "internal/modules/afaktdistrib/internal/adapters/installation/installation_test.go#TestCleanKeepsWhatIsUsed"
    shows: stand-in
  - test: "internal/modules/afaktdistrib/internal/adapters/installation/installation_test.go#TestCleanReportsWhatItCannotMove"
    shows: stand-in
  - test: "internal/platform/program/program_internal_test.go#TestHoldThroughLink"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/afakt.yaml]
  can-cause: [command-name-taken.md]
x-afakt-code:
  - file: internal/support/program/program.go
    names: [Hold, checkDamage, Find]
  - file: internal/adapter/outbound/installation/installation.go
    names: [Clean, remove]
  - file: internal/adapter/outbound/installation/add.go
    names: [repair]
  - file: internal/modules/afaktdistrib/internal/adapters/installation/installation.go
    names: [Clean, remove]
  - file: internal/platform/program/program.go
    names: [Hold, findFile]
---

# A program's version goes away while it runs

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [afakt](../../../../../systems/afakt.yaml) | Fail | 2 | 1 | 2 | Reproduced | Stand in |

A server, a worker, or a workload's supervisor can run for weeks. Meanwhile, `afaktup` installs new versions and removes old ones. A program needs the other files of its own version. For example, `afakt` and a worker with a name start `afakt-workload` from their own folder.

## Effect

The program that runs goes on, because the system keeps its file. Windows even refuses to delete or move a program that runs. It can't start another program of its version anymore. That doesn't affect the server, which starts none. But a worker with a name starts `afakt-workload` for each agent launch. Until that worker restarts, every launch fails. The commands stop working too if someone deleted the installation or moved the home folder. Severity is 2, because work stops until a person acts, and nobody loses any.

## Cause

- **An update:** `afaktup` keeps each version that a program runs from, so this alone isn't enough.
- **Someone deletes the lock file `in-use`.** The program's lock then doesn't protect the version. After the next install repaired that file, `afaktup` removed the version under a running server.
- **Someone deletes the installation** by hand.
- **The home folder gets another path.** The links contain the full path, so `afakt` leads nowhere. `afaktup install` [refuses to replace the commands](command-name-taken.md), and repairs nothing until someone deletes them.

Reproduced at `00763aa28` on Linux with real bundles, a real server, and a small program that calls the installation code. The third cause and the worker's failed launches come from reading the code. For the last one, the built `afaktup` installed a real release, and the home folder then got another name. Probability is 1, because the lock and its tests prevent the ordinary case.

## Prevention

Each program locks `in-use` in its version's folder before it does anything else, apart from `afakt-workload-proxy-next`, whose sandbox on Windows doesn't open files of the installation. Its supervisor, `afakt-workload-next`, starts it from the supervisor's own folder, and the supervisor's shared lock covers its proxy too. `afaktup` removes a version only if it gets that lock for itself. If `in-use` is missing, it keeps the version.

On Windows, only `afaktup-next` installs yet. A program that starts through its junction `current` or `updater` asks once where its file is, and keeps to that version after the junction moves. Windows also moves no folder with an open file below it, and the cleanup's own lock is such a file. To get past that, the cleanup lets go of the lock and moves the folder once more. If a program takes its lock at that moment, the version stays until the next cleanup.

## Detection

A program that starts while its version changes says `afaktup is changing this version: run the command again`. That's wrong for a program that never belonged to `afaktup`, if its folder is in one called `versions`, such as `~/versions/mine`. It never starts there.

If `in-use` is missing, the cleanup says `keep`, with the folder and `run "afaktup install" to repair it`. That works only for the newest version. An older one gets the same warning at each cleanup, until someone deletes its folder.

When a worker's launch fails, its log says `agent workload didn't start`, with `afakt-workload is missing from`, the folder, and `install the release again`. The result has the reason `workload-not-started`.

On Windows, a cleanup that can't move a version warns with `remove` and the folder, followed by the system's own text, such as `being used by another process`. That happens when some other program still has a file of that version open, for example a tool that scans new files. You don't need to act, because the next cleanup tries again.

If the home folder moved or the installation is gone, the shell doesn't find `afakt` and `afaktup`, although their links are still in `~/.local/bin`.

A version whose folder only lacks a program is an [incomplete release](release-incomplete.md).

## Handling

### What afakt does

A program refuses to start from a version that `afaktup` is removing. Programs that already run aren't told.

### What to do

- **After the error `afaktup is changing this version`:** run the command again. It can also come from a program in a folder called `versions`, and then only moving the program to another folder helps.
- **If a version is missing:** run `afaktup install`. You don't have to restart a running server. When the shell doesn't find `afaktup` either, download it again and run that copy with `install`.
- **If a worker's launches fail:** install the release as in the step before. Stopping the worker ends a run that it still has, so wait for that run first. Then stop the worker, start it again, and send the requests of the failed launches again.
- **After the profile folder moved on Windows:** the junctions `current` and `updater` lead nowhere. Download `afaktup` again, and run it with `install`, which points them at the new place. Nobody has tried this.
- **After the home folder moved:** delete the links `afakt` and `afaktup` in `~/.local/bin`. Then run `afaktup` from [the folder of the newest version](../../../manual/reference/commands/afaktup/afaktup-install.1.md#description) with `install`. It repairs the other links too.
- **After the warning `keep` for an older version:** make sure that no program runs from its folder, then delete it.

### Not built yet

Nobody has decided whether `afaktup` should also replace the two commands after a move.
