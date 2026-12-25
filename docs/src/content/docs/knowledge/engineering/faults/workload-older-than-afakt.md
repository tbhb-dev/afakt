---
type: Fault
title: A running workload is older than afakt
description: After an update, afakt may not understand a workload that the previous version started.
x-afakt-id: 01mafncw98fntbjytnknf62bxg
x-afakt-fault-status: draft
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
  - test: "internal/adapter/outbound/vmprovider/follow_test.go#TestTaskWithoutAnswer"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/lost.go
    names: [Adopt, Lost]
  - file: internal/adapter/outbound/vmprovider/provider.go
    names: [explain]
---

# A running workload is older than afakt

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Fail | 3 | 2 | 6, critical | Reproduced | Stand in |

A workload keeps running while someone updates `afakt`. Its record still comes from the old version, as do its supervisor and its guest.

## Effect

If the new version stores or sends something differently, `exec` and `shell` don't work on the workload. If it also looks for the workload in another place, `list` and `delete` don't work either. The workload keeps running. Severity is 3 because it takes a person to repair.

## Cause

An update that changes how `afakt` stores a workload's record or talks to its supervisor. Such changes are rare, so probability is 2, a guess. One did on 2026-12-22, when the default folder on a Mac moved to `~/Library/Application Support/dev.afakt/`. From reading the code, a later version doesn't find workloads in the old folder.

The requests changed on 2026-12-25. At `2d340b6f4`, `exec` told the difference within about a second, and `list` and `delete` worked.

## Prevention

Before you upgrade, save any files you need from your local workloads and delete them with `afakt workload delete`. Create new workloads after the upgrade.

## Detection

If the folder has changed, the command fails at once with `no such local workload` or `workload stopped`, although the workload is running. If only the requests have changed, `exec` and `shell` say that the workload `may be from another version of afakt`, and which command deletes it.

## Handling

### What afakt does

The command fails. The workload keeps running.

### What to do

If the error contains a `delete` command, run that. It deletes the workload's files too. If `afakt` doesn't find a workload that's still running, end its `afakt-workload` process by hand. Its files stay. On macOS, afakt no longer reads `~/.local/state/afakt/workloads` or `$XDG_STATE_HOME/afakt/workloads`. Once you've saved what you need, you can [remove the old folder by hand](../../../manual/reference/commands/afakt/afakt-workload.1.md#before-you-upgrade-on-macos).

### Not built yet

Nothing.
