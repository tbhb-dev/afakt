---
type: Fault
title: afaktup can't read the record of its last update
description: afaktup can't make sense of the file that says how its last update ended.
x-afakt-id: 01maqjtkp0fg4t5ajwk1xkrtnx
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-25T21:45:38Z"
x-afakt-fault-step: read-record
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-response: recover
x-afakt-fault-severity: 1
x-afakt-fault-probability: 1
x-afakt-fault-criticality: 1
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
  - file: internal/adapter/outbound/installation/try.go
    names: [tryCheck]
---

# afaktup can't read the record of its last update

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Updater](../../../../../systems/updater.yaml) | Recover | 1 | 1 | 1 | Reproduced | Stand in |

`afaktup` keeps the result of its last update in the file `state/last-run.json`, beside its versions. `afaktup update` reads it to decide whether to wait.

## Effect

`afaktup` forgets the failures and can try the release sooner than planned. If the version is already present, that attempt uses the files on disk.

If `afaktup` can't open or read the file at all, an `afaktup install` that brings a newer `afaktup` fails. `afakt` may already be on the new version by then, but `afaktup` stays on its old one.

Severity is 1. The harm is a delay, or a try that comes too soon.

## Cause

Something other than `afaktup` changed the file, or the disk damaged it. `afaktup` itself writes the whole file under another name and then renames it. A run that stops partway leaves the old record or the new one. Reproduced at `ed3af7ba2` with a throwaway program that ran an update over a file with only `{`. The failed install comes from reading the code at `83f511828`. Probability is 1, a guess.

## Prevention

Only your account can read and write the file. On Windows, it gets the rights of its folder.

## Detection

None from `afaktup update`. It may try a failed release again before the wait is over.

If `afaktup install` can't open the file, it fails with `copy the state: open last-run.json` and the cause. If the disk fails while `afaktup` reads the file, the error has a longer path that ends in `last-run.json`.

## Handling

### What afakt does

For `afaktup update`, a record that it can't read, or one with a negative count of failures, counts as empty. The next update that ends writes a new one.

Before `afaktup install` moves to a newer `afaktup`, it tries that one with a copy of the folder `state`. The text in the record doesn't matter there, but the install stops if it can't copy the file.

### What to do

Nothing, unless `afaktup install` fails and names `last-run.json`. That file has only the result of the last update, so you can lose it. Delete it from the folder `state`, and run `afaktup install` again.

### Not built yet

Nobody has decided whether `afaktup install` should go on without a record that it can't read.
