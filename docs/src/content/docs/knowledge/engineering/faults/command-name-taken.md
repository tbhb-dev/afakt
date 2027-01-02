---
type: Fault
title: Something else has the name of an afakt command
description: afaktup finds another file in the place of its commands, and leaves it there.
x-afakt-id: 01mamxr85beevr0nxvbcw0t2mt
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T21:01:45Z"
x-afakt-fault-step: link-commands
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/installation/installation_test.go#TestLinkCommandsKeepsForeignEntries"
    shows: stand-in
  - test: "internal/app/update/install_test.go#TestInstallKeepsForeignFiles"
    shows: stand-in
  - test: "internal/app/update/update_test.go#TestUpdateMovesEachLink"
    shows: stand-in
  - test: "test/e2e/afaktup/install_test.go#TestForeignFile"
    shows: stand-in
  - test: "test/e2e/afaktup/install_test.go#TestUpdateLeavesCommands"
    shows: stand-in
  - test: "internal/modules/afaktdistrib/internal/adapters/installation/installation_test.go#TestCommandsInPlaceKeepsForeignEntries"
    shows: stand-in
  - test: "internal/platform/osdrivers/programs/programs_windows_test.go#TestPointKeepsWhatIsInTheWay"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/updater.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/installation/links.go
    names: [Foreign, Link]
  - file: internal/app/update/install.go
    names: [Install]
  - file: internal/platform/osdrivers/programs/programs_windows.go
    names: [Point, isJunction]
---

# Something else has the name of an afakt command

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Updater](../../../../../systems/updater.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

`afaktup install` puts links to `afakt` and `afaktup` into `~/.local/bin`. Something else can already have one of these names there.

## Effect

`afaktup install` stops and doesn't install a new version. `afaktup update` still moves the installed versions, and leaves the other file. Someone who types `afakt` gets the other file, which may be an old version that nothing updates anymore. Severity is 2, because nobody can use the new version by its name until a person acts.

## Cause

- An older copy of the Python script for workers put `afakt` there on Linux. The current script installs `afakt-worker` instead.
- Someone built or downloaded `afakt` and put it there.
- [The home folder has another path now](version-removed-while-running.md#cause), so the old links of `afaktup` count as foreign too.
- On Windows, where only `afaktup-next` installs yet, the commands are in the junction `current`. A file or an ordinary folder in its place, or at `current.next` or `updater.next`, is in the way. A first install that stops between making the folder `current.next` and turning it into a junction leaves such a folder. Nobody has triggered this cause: it comes from the code.

Reproduced at `00763aa28` with a real bundle and a small program that calls the installation code, and with the older script and stand-ins for its tools. On top of `597232575`, with a published release, an update left such a file in place and exited with status 0. Probability is 2, a guess, because nobody knows which computers have such a file.

## Prevention

None.

## Detection

`afaktup install` fails with `files in the way: move them, then run "afaktup install" again`, followed by each path. If a file appears while the install runs, the error is `afaktup didn't make this, so it stays`. On Windows, something at `current.next` or `updater.next` fails the install with `not a link`, after the download. `afaktup update` doesn't report the file.

## Handling

### What afakt does

`afaktup install` checks both names before it downloads anything, and again before it adds a link. `afaktup update` doesn't change either name. Whatever is there stays. A version that it installed earlier stays in its folder.

### What to do

If `afakt-worker.service` still starts `~/.local/bin/afakt`, replace the service and its update script first, as `deploy/worker/README.md` describes. Otherwise the worker can't start again after you move that file.

Windows has one case of its own. If a stopped install left an empty folder `current.next` or `updater.next` behind, you can delete it and run `afaktup install` again. There's nothing in it to lose. Not so for files.

Move the files from the error message to another folder, and run `afaktup install` again. Don't delete one that you don't recognize: it can be the only copy of a program.

### Not built yet

Nobody has decided whether `afaktup` should also replace the two commands after the home folder moved.
