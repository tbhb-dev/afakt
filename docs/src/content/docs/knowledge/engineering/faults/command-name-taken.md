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
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/installation/installation_test.go#TestLinkCommandsKeepsForeignEntries"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/updater.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/installation/links.go
    names: [Foreign, LinkCommands]
  - file: deploy/worker/worker_update.py
---

# Something else has the name of an afakt command

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Updater](../../../../../systems/updater.yaml) | Fail | 2 | 3 | 6, critical | Reproduced | Stand in |

`afaktup` puts links to `afakt` and `afaktup` into `~/.local/bin`. Something else can already have one of these names there.

## Effect

`afaktup` adds neither of its commands. Someone who types `afakt` gets the other file, which may be an old version that nothing updates anymore. Severity is 2, because nobody can use the new version by its name until a person acts.

## Cause

- The Python script for workers installs a program at the same path on Linux, `~/.local/bin/afakt`. Each Linux computer with that script has this problem.
- Someone built or downloaded `afakt` and put it there.
- [The home folder has another path now](version-removed-while-running.md#cause), so the old links of `afaktup` count as foreign too.

If the script for workers runs after `afaktup`, it replaces the link with its own file.

Reproduced at `00763aa28` with a real bundle and a small program that calls the installation code, and with the script and stand-ins for its tools. No command of `afaktup` does it yet. Probability is 3, because every move from the script to `afaktup` leads here.

## Prevention

None.

## Detection

The error is `afaktup didn't make this, so it stays`, followed by each path. For links from an older home folder, that's wrong.

## Handling

### What afakt does

`afaktup` checks both names before it adds a link. Whatever it finds there stays. The installed version stays in its folder.

### What to do

Look at the files from the error message, delete the ones that you don't need, and install again. On a computer with the script for workers, turn off `afakt-worker-update.timer` first, or the script puts its file back.

### Not built yet

The plan is that `afaktup` runs the worker as well, and that the script goes away.
