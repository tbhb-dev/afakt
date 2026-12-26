---
type: Fault
title: afaktup can't read an installed version
description: A disk error or denied access prevents afaktup from reading the installation.
x-afakt-id: 01mar0s23cfyc9nmjjc7724twp
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6
  at: "2026-12-26T01:55:00Z"
x-afakt-fault-step: find-installation
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 1
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 2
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
  - file: internal/app/update/update.go
    names: [Update]
---

# afaktup can't read an installed version

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Updater](../../../../../systems/updater.yaml) | Fail | 1 | 2 | 2 | Reproduced | Stand in |

`afaktup` checks where the links `current` and `updater` lead before it applies a release.

## Effect

The command stops, and the installed versions stay in place. Severity is 1 because the update can run again after access returns.

## Cause

The disk returns an error, or the account lacks permission to search a folder. The permissions test removes search permission from a folder of its own. The update test uses a stand-in and a release list older than the installation. Disk hardware failures come from reading the code. Probability is 2, a guess.

## Prevention

None.

## Detection

Standard error names the path and the cause, such as `stat PATH: permission denied`.

## Handling

### What afakt does

It leaves the installation in place and reports the error before downloading anything. A later install can repair a missing folder or a link that leads elsewhere.

### What to do

Check the disk and access to the path in the error. Run the command again once the path is readable.

### Not built yet

None.
