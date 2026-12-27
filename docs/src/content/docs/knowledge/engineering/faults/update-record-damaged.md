---
type: Fault
title: afaktup can't read the record of its last update
description: afaktup can't make sense of the file that says how its last update ended.
x-afakt-id: 01maqjtkp0fg4t5ajwk1xkrtnx
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-25T21:45:38Z"
x-afakt-fault-step: read-record
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-response: recover
x-afakt-fault-severity: 1
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/cmd/afaktup/afaktup/releases_test.go#TestInstallAndUpdate"
    shows: stand-in
  - test: "internal/adapter/outbound/installation/record_test.go#TestLoadRecord"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/updater.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/installation/record.go
    names: [Load, Save]
---

# afaktup can't read the record of its last update

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Updater](../../../../../systems/updater.yaml) | Recover | 1 | 2 | 2 | Reproduced | Stand in |

`afaktup` keeps the result of its last update in the file `state/last-run.json`, beside its versions. `afaktup update` reads it to decide whether to wait.

## Effect

`afaktup` forgets the failures and can try the release sooner than planned. If the version is already present, that attempt uses the files on disk. Severity is 1.

## Cause

Something other than `afaktup` changed the file, or the disk damaged it. `afaktup` writes the whole file under another name and then renames it. After a stopped run, the old record or the new one is there. Reproduced at `ed3af7ba2` with a throwaway program that ran an update over a file with only `{`. Probability is 2, a guess.

## Prevention

Only your account can read and write the file. On Windows, it gets the rights of its folder.

## Detection

None.

## Handling

### What afakt does

A record that it can't read, or one with a negative count of failures, counts as empty. The next update that ends writes a new one.

### What to do

Nothing.

### Not built yet

Nothing.
