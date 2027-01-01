---
type: Fault
title: A program of the release is missing
description: afakt needs another program from its own folder, and that program isn't there.
x-afakt-id: 01manbys5efjzswaem3d6fvw0b
x-afakt-fault-status: approved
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
  - test: "internal/bootstrap/localworkload/localworkload_test.go#TestMissingSupervisorOfInstalledVersion"
    shows: stand-in
  - test: "internal/cmd/afakt/afakt/afakt_test.go#TestWorkerHandoff"
    shows: stand-in
  - test: "internal/cmd/afaktup/afaktup/releases_test.go#TestInstallAndUpdate"
    shows: stand-in
  - test: "internal/cmd/afaktup/afaktup/releases_test.go#TestInstallKeepsWhatWorks"
    shows: stand-in
  - test: "internal/adapter/outbound/installation/try_test.go#TestTryProgramsWithOneFault"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/afakt.yaml]
x-afakt-code:
  - file: internal/support/program/program.go
    names: [Find]
  - file: internal/adapter/outbound/installation/try.go
    names: [Try]
  - file: internal/app/update/update.go
    names: [Update, try]
---

# A program of the release is missing

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [afakt](../../../../../systems/afakt.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

The programs of a release share one folder. `afakt` starts `afakt-server`, `afakt-worker` and, on a Mac or Linux, `afakt-workload` from there. A worker with a name on a Mac needs `afakt-workload` too, because it runs agents.

## Effect

`afakt` can't start a server without `afakt-server`, or a worker without `afakt-worker`. Workloads on this computer can't start without `afakt-workload`. Other commands still work. Severity is 2, because a person has to install the release again.

## Cause

- Someone copied or downloaded only one program, such as `afakt`. The Python script for workers installs only `afakt-worker`.
- Someone deleted a program from the folder.
- The release itself lacks the program.

Reproduced at `9dfdb7b98` on Linux with a real `afakt` alone in a folder. The other two causes come from reading the code, and from tests with scripts in place of the programs. Probability is 2, a guess.

## Prevention

`afaktup` installs all files of a release together. Before `afakt` moves to a new version, `afakt`, `afakt-server`, `afakt-worker`, and `afakt-workload` have to be there. Each program except `afaktup` has to start and report the release's version. Cloud Hypervisor, another vendor's program, only has to start. Before `afaktup` moves, the new `afaktup` has to run `check --json` in an empty home folder with a copy of the state, and find and verify a release. A failed trial leaves its link on the old version. `afaktup` doesn't notice a release for Linux without Cloud Hypervisor.

## Detection

The error names `afakt-server`, `afakt-worker`, or `afakt-workload`, then says `is missing from` with the folder path, followed by `install the release again`.

If a new release lacks `afakt`, `afakt-server`, `afakt-worker`, or `afakt-workload`, `afaktup` names the program and the version, then says `it's missing or can't run`. If a program of the release is from another build, `afaktup` names it the same way, then says `it gives another version`.

Cloud Hypervisor, which is part of a release for Linux, has [an error of its own](virtualization-unavailable.md#detection).

## Handling

### What afakt does

It starts nothing. A program somewhere else on the computer doesn't count, because it could be from another version.

If a new release fails its trial, `afaktup update` tries it again after 10, 20, 40, and then every 60 minutes. Only the second try downloads it again. A newer release doesn't wait. Once `afakt` and `afaktup` are both on the newest release, `afaktup update` reports success, even if a program is missing. Only `afaktup install` repairs that. On a Mac, `afaktup service enable updater` lets the system run `afaktup update` every five minutes.

### What to do

Run `afaktup install`. It downloads the newest release and restores what's missing or damaged. That worked for a real release with one deleted program and one damaged program. If it finds [another file in the place of a command](command-name-taken.md), move that file away first.

The command repairs only what `afaktup` installed. If a worker from the Python script reports that `afakt-workload` is missing, put that program from the same release beside the worker. Repeat that after each update, because the script replaces only the worker.

If `afaktup install` itself says that a program is missing, the release is incomplete. Your older version, if you had one, stays in use. A release for Linux is also incomplete if its install succeeds and the installed `afakt` still reports that Cloud Hypervisor is missing. Wait for the next release, then run `afaktup install` again.

### Not built yet

The plan is that `afaktup` keeps `afakt` on the old version if a new release for Linux lacks Cloud Hypervisor.
