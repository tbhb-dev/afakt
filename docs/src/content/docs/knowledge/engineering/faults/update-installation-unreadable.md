---
type: Fault
title: afaktup can't read an installed version
description: A disk error or denied access prevents afaktup from reading the installation.
x-afakt-id: 01mar0s23cfyc9nmjjc7724twp
x-afakt-fault-status: approved
generated:
  by: codex/gpt-6
  at: "2026-12-26T01:55:00Z"
x-afakt-fault-step: find-installation
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/installation/installation_test.go#TestLinkedHereReportsPermissionErrors"
    shows: stand-in
  - test: "internal/app/update/update_test.go#TestUpdateStopsWhenUpdaterCannotBeRead"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/updater.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/installation/links.go
    names: [LinkedHere]
  - file: internal/adapter/outbound/installation/installation.go
    names: [Lock]
  - file: internal/app/update/update.go
    names: [Update]
---

# afaktup can't read an installed version

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Updater](../../../../../systems/updater.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

`afaktup` checks where the links `current` and `updater` lead before it applies a release.

## Effect

The command stops, and the installed versions stay in place. The commands `afakt` and `afaktup` lead through the same links, so they don't start if your account can't search the folder with the versions. Severity is 2, because someone has to restore access, without a loss.

## Cause

The disk returns an error, or the account lacks permission to search a folder. One test removes search permission from a folder of its own, and another uses a stand-in for the installation. Both passed at `83f511828` on macOS. Disk errors, and commands that don't start, come from reading the code. Probability is 2, a guess.

## Prevention

None.

## Detection

The command fails with status 1. The error has `failure: update: stat` for an update and `check: stat` for a check. For an install, the version comes before `stat`. Then come the path and the system's reason, such as `permission denied`, or an input/output error. If a disk error keeps `afaktup` from reading the link itself, the error has `read link: readlink` instead of `stat`.

When your account can't use the installation's folder itself, for example because another account owns it, an update has `failure: update: prepare` and an install has `failure: install: prepare`, followed by the folder and the reason, such as `operation not permitted`. A check can then have `check: read link: readlink`.

If the installed `afaktup` doesn't start, the shell reports an error instead.

## Handling

### What afakt does

It leaves the installation in place and reports the error before it downloads a version. A later install can repair a missing folder or a link that leads elsewhere.

### What to do

Check the disk, and your access to the path in the error and the folders above it. If the shell gave the error, check [the folder with the versions](../../../manual/reference/commands/afaktup/afaktup-install.1.md#description). Run the command again once you have access.

### Not built yet

Nothing.
