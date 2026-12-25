---
type: Fault
title: Something interrupts an update by afaktup
description: afaktup stops partway through an install or an update. The old version still works.
x-afakt-id: 01mamxr85kffvt6shk5btnjabz
x-afakt-fault-status: draft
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
  - test: "internal/adapter/outbound/installation/add_test.go#TestAddFinishesARepair"
    shows: stand-in
  - test: "internal/adapter/outbound/installation/installation_test.go#TestStaging"
    shows: stand-in
  - test: "internal/adapter/outbound/installation/installation_test.go#TestLockWaits"
    shows: stand-in
  - test: "internal/adapter/outbound/installation/try_test.go#TestTryCheck"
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
    names: [Staging, remove]
  - file: internal/driver/programs/programs.go
    names: [Point]
  - file: internal/adapter/outbound/installation/try.go
    names: [TryCheck]
---

# Something interrupts an update by afaktup

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Updater](../../../../../systems/updater.yaml) | Recover | 1 | 2 | 2 | Reproduced | Stand in |

`afaktup install` first removes the versions that nothing uses. Then it unpacks a new one beside the old one, and moves the links `current` and `updater` to it. Ctrl-C or a crash can stop it at any point, and so can a power loss.

## Effect

Both commands still work. They run either the old version or the new one. After a crash, an unfinished version, or an old one that `afaktup` was removing, stays in the folder `staging`. After Ctrl-C, `afaktup` deletes the unfinished version itself. That's up to about 270 MB. Severity is 1.

## Cause

Someone cancels the update, the computer restarts, or something ends the process. Reproduced at `00763aa28` with real bundles of the four programs, and a small program that takes the steps of an update. In 19 of 24 tries, `kill -9` came before the end. Both commands worked each time, and the next run finished the update and emptied `staging`. Nobody has tried a power loss. The built `afaktup install` also ended with Ctrl-C and with `kill -9` during a real download. The next run finished both times. Probability is 2, a guess.

## Prevention

- A version gets its final name in one step, once all its files are on the disk.
- A link always leads to the old version or the new one.
- Only one `afaktup` at a time changes the installation. Its lock ends with the process.

## Detection

None. If the stop came between the two links, a check says that there's an update.

## Handling

### What afakt does

The next run empties `staging` and starts again. If the new version was already in place, `afaktup install` repairs that and keeps the files that are fine.

The rules for unattended updates are in place too, but no command starts them yet. Such an update saves itself as failed before its work. After a crash or a power loss, the next run waits 10 minutes before it tries the same release, and longer after each further try. After Ctrl-C, it puts back the record from before and doesn't wait.

### What to do

Run `afaktup install` again.

### Not built yet

None.
