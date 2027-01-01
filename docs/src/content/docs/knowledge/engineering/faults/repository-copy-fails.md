---
type: Fault
title: afakt can't copy a repository
description: A failure while preparing or copying a repository into a workload.
x-afakt-id: 01map6wnv2fkfawz8f2z6yvymk
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-25T08:58:29Z"
x-afakt-fault-step: read-repository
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
  - test: "internal/adapter/outbound/gitbundle/git_internal_test.go#TestOwner"
    shows: stand-in
  - test: "internal/adapter/outbound/gitbundle/git_internal_test.go#TestRunLimitsOutput"
    shows: stand-in
  - test: "internal/adapter/outbound/gitbundle/head_internal_test.go#TestCommitRefusals"
    shows: real-service
  - test: "internal/adapter/outbound/gitbundle/bundle_internal_test.go#TestMissingObject"
    shows: real-service
  - test: "internal/adapter/outbound/gitbundle/bundle_internal_test.go#TestShallowRepository"
    shows: real-service
  - test: "internal/adapter/outbound/gitbundle/outcomes_internal_test.go#TestBundleCleanup"
    shows: stand-in
  - test: "internal/adapter/outbound/gitbundle/copy_test.go#TestSendRepository"
    shows: stand-in
  - test: "internal/adapter/outbound/gitbundle/copy_test.go#TestSendRepositoryError"
    shows: stand-in
  - test: "internal/app/workload/repository_internal_test.go#TestCreateRepository"
    shows: stand-in
  - test: "internal/app/workload/repository_internal_test.go#TestSendRepositoryLimit"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/create-command.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/gitbundle/git.go
    names: [find, checkVersion, run, runTo]
  - file: internal/adapter/outbound/gitbundle/head.go
    names: [head]
  - file: internal/adapter/outbound/gitbundle/bundle.go
    names: [Bundle, makeBundle, bundle, pack, unbundled]
  - file: internal/app/workload/repository.go
    names: [sendRepository, createWithRepository, killFailedCopy, writeRepositoryMessage]
  - file: internal/app/workload/start.go
    names: [Create]
  - file: internal/adapter/inbound/supervisorlink/repository.go
    names: [repository, answer, send]
  - file: internal/modules/workloads/internal/app/workload_repository.go
    names: [runInRepository, result]
  - file: internal/modules/workloads/internal/app/workload_repository_bundles.go
    names: [Bundle, Add]
---

# afakt can't copy a repository

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Create command](../../../../../systems/create-command.yaml) | Fail | 2 | 2 | 4 | Reproduced | Real service, Stand in |

To copy a repository, afakt first reads its current commit. It runs the Git on the computer for that, and that Git or the repository itself can stop it. `afakt workload create --local --repo` uses this path.

## Effect

The caller gets an error, so there's nothing to copy, and afakt changes nothing in the repository. Severity is 2, because a person has to change something before it works.

## Cause

- There's no `git` on `PATH`, or the first one is behind a relative entry such as `.`.
- Git is older than 2.45.0, or afakt can't read its version.
- The repository belongs to another user, and Git refuses to read it.
- The folder isn't in a repository.
- The checked-out branch has no commit yet.
- afakt can't use Git's answer. It's longer than 64 KiB, or the path of the repository's object folder has a line break.
- An object of the commit or of its history is missing. Shallow and partial clones lack some. afakt doesn't fetch it.
- Making the bundle fails while creating the temporary folder, the temporary repository, or the bundle file.
- Git hangs, such as on a network folder that doesn't answer.
- The `git` on `PATH` can't run, such as on a Mac without Apple's Command Line Tools.

At commit `c884d8e1c`, tests on Linux reproduced the first six causes, except a missing `git`. Stand-ins played the old Git, the other owner, and the long answer. `TestMissingObject` covers a missing object, `TestShallowRepository` a shallow clone, and `TestBundleCleanup` covers a Git command that fails while making the bundle. The rest comes from reading the code. How often any of this happens is a guess.

An image needs Git to unpack the bundle. Unpacking also fails when the bundle ends before Git has all its objects. Tests reproduce both failures with real Git and a simulated guest. They also cover a read error and a stopped shell. The code shows where unpacking fails when the disk fills.

## Prevention

None.

## Detection

Look for one of these texts in the error:

| Error text | Cause |
| --- | --- |
| `find git` | No usable `git` on `PATH` |
| `afakt needs Git 2.45.0 or newer` | An old Git, or one with no readable version |
| `git version:` | A `git` that can't run |
| `dubious ownership` | A repository of another user |
| `not a git repository` | A folder outside a repository |
| `there's no commit yet` | A branch with no commit |
| `can't use this answer from Git` | A long answer, or a line break in a folder's name |
| `read the repository in` | Another failure while reading the commit, such as a folder that doesn't exist. The reason follows. |
| `the repository is shallow or incomplete` | A shallow clone, or a missing object in the history, such as in a partial clone |
| `bundle commit` | Another failure while packing the commit |
| `copy repository into workload: --repo needs an image with sh and git` | An image without `sh` or `git` |
| `copy repository into workload` | Another failure while unpacking |

afakt keeps at most 256 bytes of Git's text. With a long path, that can cut off the command that Git suggests.

The last message goes on with the reason. If a command in the workload failed, that's the exit status and the end of its diagnostic as quoted text. It can also be a timeout after five minutes.

If Git hangs on the computer, `create` keeps waiting without saying that it's copying the commit.

## Handling

### What afakt does

afakt reports the error and keeps Git's ownership check. Canceling a call stops Git and the programs that it started, and removes the temporary folder. If something kills afakt without canceling the call, Git finishes its pack by itself and the temporary folder stays. In the source repository, afakt runs only `git rev-parse`, which starts none of the programs named by the repository's settings. Bundle creation takes place in a bare repository with no remotes, refs, or settings from the source repository. Missing objects cause a failure without a fetch.

When reading the bundle fails, afakt tries to stop the command, and then drops the connection without sending the end of the input. Git never takes a part for the whole bundle, even if the command won't stop. Git writes `HEAD` after checkout. A [guest that stops answering](guest-stops-answering.md) can hold up a copy for five minutes. After any failed or canceled copy, `create --repo` deletes the workload with an uncanceled context and doesn't print an ID. If deleting it leaves files behind or fails for another reason, `create` returns both errors with the workload's ID and `afakt workload delete --local ID`.

### What to do

- For a missing or old Git, install 2.45.0 or newer in a folder that `PATH` names by its full path.
- For a `git` that can't run on a Mac without Apple's Command Line Tools, install them with `xcode-select --install`. Otherwise, put a working Git 2.45.0 or newer first on `PATH`.
- For a folder outside a repository, choose a folder inside one.
- For a branch with no commit, make a commit first.
- For a line break, rename the folder.
- For a shallow repository, run `git fetch --unshallow` in it. For a partial clone or another missing object, make a full clone and copy that, because `--unshallow` doesn't help there.
- For a Git that hangs, press Ctrl-C and check the disk or network folder with the repository.
- For another owner, first make sure that you trust that user, because the repository's settings can then run programs as you. Then run `git config --global --add safe.directory FOLDER`. `FOLDER` is the folder that Git's message names, such as the top folder of the repository.

For an unpacking failure, choose an image with `sh` and `git` or address the cause in the diagnostic. Allow space for the bundle, the Git objects of the whole history, and checked-out files in the [workspace](workspace-full.md).

### Not built yet

Nobody has decided on a time limit for Git. Only the caller's own limit ends a Git that hangs.
