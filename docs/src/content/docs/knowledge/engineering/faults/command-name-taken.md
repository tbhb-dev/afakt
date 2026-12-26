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
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/installation/installation_test.go#TestLinkCommandsKeepsForeignEntries"
    shows: stand-in
  - test: "internal/app/update/install_test.go#TestInstallKeepsForeignFiles"
    shows: stand-in
  - test: "internal/app/update/update_test.go#TestUpdateMovesEachLink"
    shows: stand-in
  - test: "test/e2e/afaktup/install_test.go#TestUpdateLeavesCommands"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/updater.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/installation/links.go
    names: [Foreign, linkCommand]
  - file: internal/app/update/install.go
    names: [Install]
  - file: deploy/worker/worker_update.py
---

# Something else has the name of an afakt command

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Updater](../../../../../systems/updater.yaml) | Fail | 2 | 3 | 6, critical | Reproduced | Stand in |

`afaktup install` puts links to `afakt` and `afaktup` into `~/.local/bin`. Something else can already have one of these names there.

## Effect

`afaktup install` stops and doesn't install a new version. `afaktup update` still moves the installed versions, and leaves the other file. Someone who types `afakt` gets the other file, which may be an old version that nothing updates anymore. Severity is 2, because nobody can use the new version by its name until a person acts.

## Cause

- The Python script for workers installs a program at the same path on Linux, `~/.local/bin/afakt`. Each Linux computer with that script has this problem.
- Someone built or downloaded `afakt` and put it there.
- [The home folder has another path now](version-removed-while-running.md#cause), so the old links of `afaktup` count as foreign too.

If the script for workers runs after `afaktup`, it replaces the link with its own file.

Reproduced at `00763aa28` with a real bundle and a small program that calls the installation code, and with the script and stand-ins for its tools. Probability is 3, because every move from the script to `afaktup` leads here. On top of `597232575`, with a published release, an update left such a file in place and exited with status 0.

## Prevention

None.

## Detection

`afaktup install` fails with `files in the way: move them, then run "afaktup install" again`, followed by each path. `afaktup update` doesn't report the file.

## Handling

### What afakt does

`afaktup install` checks both names before it downloads anything, and again before it adds a link. `afaktup update` doesn't change either name. Whatever is there stays. A version that it installed earlier stays in its folder.

### What to do

Look at the files from the error message, move them away or delete them, and run `afaktup install` again. On a computer with the script for workers, turn off `afakt-worker-update.timer` first, or the script puts its file back.

### Not built yet

The plan is that `afaktup` runs the worker as well, and that the script goes away.
