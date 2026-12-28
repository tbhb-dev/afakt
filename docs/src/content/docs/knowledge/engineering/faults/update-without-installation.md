---
type: Fault
title: afaktup update needs an existing installation
description: afaktup needs an existing installation before it can update it.
x-afakt-id: 01maqqvqwyfp3bfw7xwe4d5ysm
x-afakt-fault-status: approved
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-25T23:16:31Z"
x-afakt-fault-step: find-installation
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-response: fail
x-afakt-fault-severity: 1
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "test/e2e/afaktup/afaktup_test.go#TestScripts"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/updater.yaml]
x-afakt-code:
  - file: internal/app/update/update.go
    names: [Update]
---

# afaktup update needs an existing installation

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Updater](../../../../../systems/updater.yaml) | Fail | 1 | 2 | 2 | Read in code | Stand in |

`afaktup update` needs the current user's installation of `afakt`.

## Effect

The update stops. Severity is 1 because the user can install the release and try again.

## Cause

The command ran before the first install, or the link to the current version is missing. After a move of the home folder, the links still lead to the old one. `afaktup` then treats the installation as missing. The command test uses an empty home folder. The estimate of 2 has no usage data behind it.

## Prevention

Install `afakt` for the account that runs the update.

## Detection

Standard error includes `afakt isn't installed: run "afaktup install"`.

## Handling

### What afakt does

The command exits with status 1 before reading the release list.

### What to do

Run `afaktup install` as the account that runs the update.

After a move of the home folder, `install` stops first at the old links in `~/.local/bin`, and names them:

```text
error: failure: files in the way: move them, then run "afaktup install" again: PATHS
```

Delete those links, and run the same `afaktup` with `install` again.

### Not built yet

Nothing.
