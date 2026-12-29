---
type: Fault
title: Something interrupts an update by afaktup
description: afaktup stops partway through an install or an update. A command can work as soon as its trial passes.
x-afakt-id: 01mamxr85kffvt6shk5btnjabz
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T21:01:45Z"
x-afakt-fault-step: install-version
x-afakt-fault-leads-to: not-cleaned-up
x-afakt-fault-response: recover
x-afakt-fault-severity: 1
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/app/update/update_test.go#TestUpdateRuns"
    shows: stand-in
  - test: "internal/app/update/update_test.go#TestUpdateAfterAStop"
    shows: stand-in
  - test: "internal/app/update/install_test.go#TestInstallAfterStops"
    shows: stand-in
  - test: "test/e2e/afaktup/install_test.go#TestInstallAfterADrop"
    shows: stand-in
  - test: "test/e2e/afaktup/update_test.go#TestStoppedRuns"
    shows: stand-in
  - test: "internal/adapter/outbound/installation/add_test.go#TestAddFinishesARepair"
    shows: stand-in
  - test: "internal/adapter/outbound/installation/installation_test.go#TestStaging"
    shows: stand-in
  - test: "internal/adapter/outbound/installation/installation_test.go#TestLockWaits"
    shows: stand-in
  - test: "internal/adapter/outbound/installation/try_test.go#TestTryCheck"
    shows: stand-in
  - test: "internal/cmd/afaktup/afaktup/releases_test.go#TestCheck"
    shows: stand-in
  - test: "internal/adapter/outbound/installation/record_test.go#TestSaveRecordFailure"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/updater.yaml]
x-afakt-code:
  - file: internal/app/update/install.go
    names: [Install, apply]
  - file: internal/app/update/update.go
    names: [Update, try]
  - file: internal/adapter/outbound/installation/add.go
    names: [Add, place, repair]
  - file: internal/adapter/outbound/installation/archive.go
    names: [Unpack]
  - file: internal/adapter/outbound/installation/installation.go
    names: [Clean, remove]
  - file: internal/adapter/outbound/installation/stage.go
    names: [Stage]
  - file: internal/driver/programs/programs.go
    names: [Point]
  - file: internal/adapter/outbound/installation/try.go
    names: [Try]
  - file: internal/cmd/afaktup/afaktup/afaktup.go
    names: [Main]
  - file: internal/adapter/outbound/installation/record.go
    names: [Save]
---

# Something interrupts an update by afaktup

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Updater](../../../../../systems/updater.yaml) | Recover | 1 | 2 | 2 | Reproduced | Stand in |

`afaktup install` and `afaktup update` remove old versions that nothing uses before applying a release. They unpack a new version beside the old one and move the links `current` and `updater` after their trials pass. Ctrl-C, a time limit, a crash, or a power loss can stop this at any point. `afaktup update` also stops if it can't write the record of its last run.

## Effect

An interrupted update leaves each command on its old or new version. On a first install, `afakt` is available during the `afaktup` trial if its own trial passed. If the `afaktup` trial fails, the install reports the failure and leaves the `afaktup` command absent. A first install that stops can leave one command or both missing, and `afaktup update` doesn't add them.

After a crash, an unfinished version, or an old one that `afaktup` was removing, stays in the folder `staging`. Ctrl-C lets `afaktup` delete the unfinished version itself, up to about 270 MB. The limit has the same result. If `afaktup` can't write its record, the command fails, even if the versions already moved. Severity is 1.

## Cause

Someone cancels the update, the computer restarts, or something ends the process. A wait for another `afaktup` can take the command past its limit of ten minutes. That limit doesn't count the download of a release, which has a limit of six hours. A full disk, or something in the way of `state/last-run.json`, keeps `afaktup` from writing that file. At `e169871b8`, a wait for another `afaktup` reached the limit, and a folder in the place of the record stopped an update. Reproduced at `00763aa28` with real bundles of the four programs, and a small program that takes the steps of an update. In 19 of 24 tries, `kill -9` came before the end. Both commands worked each time, and the next run finished the update and emptied `staging`. Nobody has tried a power loss. The built `afaktup install` also ended with Ctrl-C and with `kill -9` during a real download. The next run finished both times. Probability is 2, a guess.

## Prevention

- A version gets its final name in one step, once all its files are on the disk.
- A link always leads to the old version or the new one.
- Only one `afaktup` at a time changes the installation. Its lock ends with the process.

## Detection

After the limit, standard error has `afaktup stopped after ten minutes`, followed by the cause. If `afaktup` can't write the record, the command fails, and standard error names the folder `state`. The message has `last-run.json: file exists` if a folder is in the place of the record.

A crash or a power loss during an update doesn't print a message. But the next update fails during the wait, with `last update failed: the update still runs, or it stopped before its end`. If the stop came between the two links, a check says that there's an update.

During the wait after any failed update, standard error has `tries again in`, followed by the minutes left, the local time with its zone, and the reason for the failure.

## Handling

### What afakt does

The next run that doesn't have to wait empties `staging` and starts again. If the new version was already in place, `afaktup install` repairs that and keeps the files that are fine.

`afaktup update` records a failure before it starts applying a release. After a crash or power loss, a later run waits until the recorded retry time before it tries that release again. After Ctrl-C, it restores the previous record. The limit counts as a failure, like any other error. A later run waits before the next try. If `update` can't write the record before it starts, it doesn't apply the release.

### What to do

Run `afaktup install` again. If a first install stopped before it added the `afaktup` command, use the copy you downloaded for that install. After the limit, check the connection and whether another `afaktup` is still running. If `afaktup` can't write the record, free space on the disk or remove what's in the way in the folder `state`.

### Not built yet

Nothing.
