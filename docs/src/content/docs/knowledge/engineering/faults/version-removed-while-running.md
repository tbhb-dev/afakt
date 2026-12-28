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
x-afakt-fault-leads-to: work-blocked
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
  - test: "internal/cmd/afakt/afakt/afakt_test.go#TestWorkerHandoff"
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
---

# A program's version goes away while it runs

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [afakt](../../../../../systems/afakt.yaml) | Fail | 2 | 1 | 2 | Reproduced | Stand in |

A server or a workload's supervisor can run for weeks. Meanwhile, `afaktup` installs new versions and removes old ones. Each program needs the other files of its own version, because `afakt` starts `afakt-workload` from the same folder.

## Effect

The program that runs goes on, because the system keeps its file. It can't start another program of its version anymore. The server doesn't start any. Severity is 2, because the commands stop working if the installation itself is gone.

## Cause

- **An update:** `afaktup` keeps each version that a program runs from, so this alone isn't enough.
- **Someone deletes the lock file `in-use`.** The program's lock then doesn't protect the version. After the next install repaired that file, `afaktup` removed the version under a running server.
- **Someone deletes the installation** by hand.
- **The home folder gets another path.** The links contain the full path, so `afakt` leads nowhere. `afaktup install` [refuses to replace the commands](command-name-taken.md), and repairs nothing until someone deletes them.

Reproduced at `00763aa28` on Linux with real bundles, a real server, and a small program that calls the installation code. The third cause comes from reading the code. For the last one, the built `afaktup` installed a real release, and the home folder then got another name. Probability is 1, because the lock and its tests prevent the ordinary case.

## Prevention

Each program locks `in-use` in its version's folder before it does anything else. `afaktup` removes a version only if it gets that lock for itself. If `in-use` is missing, it keeps the version.

## Detection

A program that starts while its version changes says `afaktup is changing this version: run the command again`. That's wrong for a program that never belonged to `afaktup`, if its folder is in one called `versions`, such as `~/versions/mine`. It never starts there.

If `in-use` is missing, the cleanup says `keep`, with the folder and `run "afaktup install" to repair it`. That works only for the newest version. An older one gets the same warning at each install, until someone deletes its folder.

If the release directory lacks `afakt-worker`, both worker commands report `afakt-worker is missing from`, with the directory and `install the release again`. `TestWorkerHandoff` and the end-to-end test exercise this with the worker program absent.

## Handling

### What afakt does

A program refuses to start from a version that `afaktup` is removing. Programs that already run aren't told.

### What to do

- **After the error `afaktup is changing this version`:** run the command again. It can also come from a program in a folder called `versions`, and then only moving the program to another folder helps.
- **If a version is missing:** run `afaktup install`, then stop the server and start it again.
- **After the home folder moved:** delete the links `afakt` and `afaktup` in `~/.local/bin`, and run `afaktup install`. It repairs the other links too.

### Not built yet

Nobody has decided whether `afaktup` should also replace the two commands after a move.
