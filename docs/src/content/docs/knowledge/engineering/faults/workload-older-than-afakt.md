---
type: Fault
title: A running workload is older than afakt
description: After an update, afakt may not understand a workload that the previous version started.
x-afakt-id: 01mafncw98fntbjytnknf62bxg
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T01:45:00Z"
x-afakt-fault-step: attach
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/await_internal_test.go#TestAwait"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/lost.go
    names: [Adopt, Lost]
  - file: internal/adapter/outbound/vmprovider/guest.go
    names: [answers]
---

# A running workload is older than afakt

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Fail | 3 | 2 | 6, critical | Reproduced | Stand in |

A workload keeps running while someone updates `afakt`. Its record still comes from the old version, as do its supervisor and its guest.

## Effect

If the new version stores or sends something differently, `exec` and `shell` don't work on the workload. If it also can't find the workload or read its record, `list` and `delete` don't work either. The workload keeps running. Severity is 3 because it takes a person to repair.

## Cause

An update that changes how `afakt` stores a workload's record or talks to its supervisor. One came on 2026-12-22, when the default folder on a Mac moved to `~/Library/Application Support/dev.afakt/`. From reading the code, a later version doesn't find workloads in the old folder.

The requests changed on 2026-12-25. At `2d340b6f4`, `exec` told the difference within about a second, and `list` and `delete` worked.

Probability is 2. That's a guess, because nobody knows how often it happens.

## Prevention

Before you upgrade, save any files you need from your local workloads and delete them with `afakt workload delete --local ID`. Create new workloads after the upgrade.

## Detection

If the folder has changed, the command fails at once with `no such local workload`. If afakt can't read the record, `exec`, `shell`, and `delete` fail with `workload stopped`. The workload is running in both cases. If the old supervisor hangs up on a new request, `exec` and `shell` say that the workload `may be from another version of afakt`, and which command deletes it.

## Handling

### What afakt does

The command fails. The workload keeps running.

### What to do

Both steps below end everything that runs in the workload. If you need files from `/workspace`, save them first. They're in the file `work` in the workload's folder, a Linux disk image that macOS can't open by itself. [Copy it, and read the copy on a Linux computer](main-process-ends-first.md#what-to-do). The newest files can be missing. `afakt workload view --local ID` shows the folder, unless afakt can't find the workload. On macOS, look in `~/.local/state/afakt/workloads` or `$XDG_STATE_HOME/afakt/workloads` then, because afakt doesn't read those.

- **The error contains a `delete` command:** it deletes the workload's files, and you can't undo that. Run it once you've saved what you need.
- **afakt can't find the workload or read its record:** end its `afakt-workload` process by hand. The file `pid` in the workload's folder has the process ID. Check first that this process is still an `afakt-workload`, because another program can have the ID by now. The files stay, except with `run --rm`.

Once every process of an old macOS folder has ended and you've saved what you need, you can [remove the old folder by hand](../../../manual/reference/commands/afakt/afakt-workload.1.md#before-you-upgrade-on-macos).

### Not built yet

Nothing.
