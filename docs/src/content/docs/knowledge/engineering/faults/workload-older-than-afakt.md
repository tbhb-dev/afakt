---
type: Fault
title: A running workload is older than afakt
description: After an update, afakt may not understand a workload that the previous version started.
x-afakt-id: 01mafncw98fntbjytnknf62bxg
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T03:58:53Z"
x-afakt-fault-step: attach
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: read-in-code
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/lost_darwin.go
    names: [Adopt, Lost]
---

# A running workload is older than afakt

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Fail | 3 | 2 | 6, critical | Read in code | No |

A workload keeps running while someone updates `afakt`. Its record still comes from the old version, as do its supervisor and its guest.

## Effect

If the new version stores or sends something differently, `exec`, `shell`, and `delete` don't work on the workload. The workload keeps running. Severity is 3 because it takes a person to repair.

## Cause

An update that changes where or how `afakt` stores a workload's record, or how it talks to the supervisor or the guest. Few changes affect those, so probability is 2, a guess. One did on 2026-12-22, when the default folder on a Mac moved to `~/Library/Application Support/dev.afakt/`. From reading the code, a later version doesn't find workloads in the old folder.

## Prevention

Before you upgrade, save any files you need from your local workloads and delete them with `afakt workload delete`. Create new workloads after the upgrade.

## Detection

The command fails at once with an error that the workload doesn't exist or has stopped, although it's running.

## Handling

### What afakt does

The command fails. The workload keeps running.

### What to do

If you already upgraded and the workload is still running, end its `afakt-workload` process by hand. Its files stay. On macOS, afakt no longer reads `~/.local/state/afakt/workloads` or `$XDG_STATE_HOME/afakt/workloads`. Once you've saved what you need, you can [remove the old folder by hand](../../../manual/reference/commands/afakt/afakt-workload.1.md#before-you-upgrade-on-macos).

### Not built yet

Nothing.
