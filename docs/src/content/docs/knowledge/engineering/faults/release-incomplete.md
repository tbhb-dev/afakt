---
type: Fault
title: A program of the release is missing
description: afakt needs another program from its own folder, and that program isn't there.
x-afakt-id: 01manbys5efjzswaem3d6fvw0b
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T01:09:59Z"
x-afakt-fault-step: start-program
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/installation/try_test.go#TestTryPrograms"
    shows: stand-in
  - test: "internal/app/update/update_test.go#TestNewerReleaseDoesNotWait"
    shows: stand-in
  - test: "internal/cmd/afakt/afakt/afakt_test.go#TestMissingServer"
    shows: stand-in
  - test: "internal/cmd/afaktup/afaktup/releases_test.go#TestInstallAndUpdate"
    shows: stand-in
  - test: "internal/cmd/afaktup/afaktup/releases_test.go#TestInstallKeepsWhatWorks"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/afakt.yaml]
x-afakt-code:
  - file: internal/support/program/program.go
    names: [Find]
  - file: internal/adapter/outbound/installation/try.go
    names: [TryPrograms, TryCheck]
  - file: internal/app/update/update.go
    names: [Update, try]
---

# A program of the release is missing

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [afakt](../../../../../systems/afakt.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

The programs of a release share one folder. `afakt` starts `afakt-server` and, on a Mac, `afakt-workload` from there.

## Effect

`afakt` can't start a server without `afakt-server`, or a local workload without `afakt-workload`. Other commands still work. Severity is 2, because a person has to install the release again.

## Cause

- Someone copied or downloaded only `afakt`. The Python script for workers does that too.
- Someone deleted a program from the folder.
- The release itself lacks the program.

Reproduced at `9dfdb7b98` on Linux with a real `afakt` alone in a folder. The other two causes come from reading the code, and from tests with scripts in place of the programs. Probability is 2, a guess.

## Prevention

`afaktup` installs all files of a release together. Before `afakt` moves to a new version, `afakt` and `afakt-workload` have to be there, and each program of afakt except `afaktup` has to start and give the release's version. Programs of other projects, such as `cloud-hypervisor`, have their own versions, so nothing tries them. Before `afaktup` moves, the new `afaktup` has to run `check --json` in an empty home folder with a copy of the state, and find and verify a release. A failed trial leaves its link on the old version. `afaktup` doesn't notice a release without `afakt-server`.

## Detection

The error names `afakt-server` or `afakt-workload`, then says `is missing from` with the folder path, followed by `install the release again`.

## Handling

### What afakt does

It starts nothing. It doesn't look for the program elsewhere, because that one could be from another version.

The rules for unattended updates are in place, but no command starts them yet. They try a release that failed again after 10, 20, 40, and then every 60 minutes, without downloading a version that's already there. A newer release doesn't wait.

### What to do

Run `afaktup install`. It downloads the newest release and restores what's missing or damaged. That worked for a real release with one deleted program and one damaged program. If it finds [another file in the place of a command](command-name-taken.md), move that file away first.

The second attempt by `afaktup update` downloads a fresh copy of the same release to restore missing or damaged programs.

If `afaktup install` itself says that a program is missing, the release is incomplete. An older version still works if you had one. Wait for the next release, then run it again.

An `afaktup` that tries every program refuses a release with `cloud-hypervisor`, and names it:

```text
cloud-hypervisor of v0.1.0-dev.2+0000002: it gives another version: "cloud-hypervisor v55.0\n"
```

The old `afakt` stays and works.

The same run still moves `afaktup` to the new version, so run `afaktup install` once more. If something stopped the first run before `afaktup` moved, the next `install` fails with the same message, and the one after it works. Use `install`, because `afaktup update` waits for a while after a failure. A first install is different, because the failed run doesn't add the commands. The same downloaded `afaktup` fails each time it runs. Download `afaktup` from the newest release, or run `install` with the `afaktup` in the folder `updater` of [the installation](../../../manual/reference/commands/afaktup/afaktup-install.1.md).

Reproduced on Linux x86-64 with the end-to-end test's stand-in for `afaktup`, built with and without this trial of every program. The runs stopped with Ctrl-C or `kill -9` during the download or a trial.

### Not built yet

`afaktup` should also refuse a release without `afakt-server` (proposed). It doesn't look for that program yet.
