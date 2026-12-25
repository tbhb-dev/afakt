---
type: Fault
title: afakt can't copy a repository
description: afakt can't read which commit is checked out, because of the computer's Git or the repository.
x-afakt-id: 01map6wnv2fkfawz8f2z6yvymk
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-25T08:58:29Z"
x-afakt-fault-step: read-repository
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/gitbundle/git_internal_test.go#TestFindRefusesOldVersions"
    shows: stand-in
  - test: "internal/adapter/outbound/gitbundle/git_internal_test.go#TestFindRefusesRelativeEntries"
    shows: stand-in
  - test: "internal/adapter/outbound/gitbundle/head_internal_test.go#TestCommitRefusals"
    shows: real-service
  - test: "internal/adapter/outbound/gitbundle/head_internal_test.go#TestOwner"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/create-command.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/gitbundle/git.go
    names: [find, checkVersion, run]
  - file: internal/adapter/outbound/gitbundle/head.go
    names: [ReadHead, head, commit]
---

# afakt can't copy a repository

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Create command](../../../../../systems/create-command.yaml) | Fail | 2 | 2 | 4 | Reproduced | Real service, Stand in |

To copy a repository, afakt first has to read which commit `HEAD` stands for. It uses the Git on the computer, and that Git or the repository can stop it. No command in afakt does this yet.

## Effect

The caller gets an error and no commit, so there's nothing to copy, and afakt changes nothing in the repository. Severity is 2, because a person has to change something before it works.

## Cause

- There's no `git` on `PATH`, or the first one is behind a relative entry such as `.`.
- Git is older than 2.45.0, or afakt can't read its version.
- The folder isn't in a repository, or the checked-out branch has no commit yet.
- The repository belongs to another user, and Git refuses to read it.
- The path of the repository's object folder has a line break.
- Git hangs, such as on a network folder that doesn't answer. This one comes from reading the code.

At commit `407006c10`, the listed tests reproduced the other causes on Linux. Stand-ins played the old Git and the other owner. How often any of this happens is a guess.

## Prevention

None.

## Detection

Look for one of these texts in the error:

| Error text | Cause |
| --- | --- |
| `find git` | No usable `git` on `PATH` |
| `afakt needs Git 2.45.0 or newer` | An old Git, or one with no readable version |
| `there's no commit yet` | A branch without a commit |
| `git rev-parse:` and Git's own words | No repository, or another owner |
| `has a line break in its name` | The object folder's path |

afakt keeps at most 256 bytes of Git's text. With a long path, that can cut off the command that Git suggests.

## Handling

### What afakt does

It reports the error. It leaves Git's check of the owner on, and never sets `safe.directory`. A canceled call ends the Git that's running.

### What to do

- For a missing or old Git, install 2.45.0 or newer in a folder that `PATH` names by its full path.
- For a repository without a commit, make one.
- For another owner, first make sure that you trust that user, because the repository's settings can then run programs as you. Then run `git config --global --add safe.directory FOLDER`.

### Not built yet

Nobody has decided on a time limit for Git. Only the caller's own limit ends a Git that hangs.
