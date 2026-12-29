---
type: Architecture
title: The workspace volume
description: The volume for a workload's project files, with its sources, its owner, other volumes inside it, the patch, and its deletion.
x-afakt-id: 01mb207ezmepvayt6a6ccb0zqd
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T22:41:43Z"
tags: [afakt, workspaces, architecture]
sidebar: {order: 0.5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The workspace volume

A **workspace** is the volume of a workload for the project's files, at `/workspace`. It has a disk of its own, and starts empty or from Git. Like any other volume, it belongs to its workload. The next instance has the same files, and a delete of the workload deletes them. A workspace doesn't have an ID.

The operator decided these semantics. **This design replaces everything that `main` has for workspaces,** without a way to convert anything. Prebuilt workspaces come [later](#prebuilt-workspaces-later).

## The volume

- **It's mounted at `/workspace`** in every container of `containers`. `/mnt/workload/workspace` is a symbolic link to it, beside [`input` and `output`](../workloads/input-output.md). The mount is at `/workspace` because Git and other tools record the path without links. It also hides a folder of that name in an image, which a link couldn't replace.
- **Init containers and sidecars mount it only if they ask for it.** The volume's name is `workspace`, and no other volume can have that name.
- **It belongs to the user and group of the default container's main process.** The guest sets that once, before the first command. Files keep their owners when somebody later changes the container's `user`.
- **Its disk has a size in `resources.disks`,** as today.
- **A [snapshot](../workloads/snapshots.md) has it like every other disk.**

## Sources

| `workspace` in the spec | The workload starts with |
| --- | --- |
| Missing | An empty folder, without Git. That's the default |
| `git` | A clone of a repository over HTTPS |
| `folder` | One commit of a repository in a folder on the server's computer |

A spec has at most one of `git` and `folder`.

### `git`

```yaml
workspace:
  git:
    repository: https://github.com/acme/widgets.git
    ref: main
    branch: agent/fix-login
    createBranch: true
```

| Field | Meaning |
| --- | --- |
| `repository` | The address, with `https`. It has no user name and no password |
| `ref` | A branch, a tag, or the whole ID of a commit. Without it, the default branch of the repository |
| `branch` | The branch to work on |
| `createBranch` | Create `branch` if the repository doesn't have it. `false` by default |

The fields resemble `git worktree add`, for the main worktree of a new clone. A `git` volume of the second RFC gets the same ones.

| `branch` | The repository has it | The workspace |
| --- | --- | --- |
| Given | Yes | Is on that branch, at its newest commit. `ref` doesn't matter then |
| Given, with `createBranch` | No | Is on a new branch that starts at `ref` |
| Given, without `createBranch` | No | Fails with `BranchNotFound` |
| Missing | | Has `ref` itself. A tag or a commit gives a detached `HEAD` |

**The guest clones, as the user of the default container.** For a private repository, an entry of [`credentials`](../../../rfcs/0009-credential-brokering/index.md) covers the clone. The workspace's own fields don't refer to a secret.

### `folder`

```yaml
workspace:
  folder:
    path: /Users/me/src/example
    commit: FULL_COMMIT_ID
```

The server reads this commit with its history from the repository, and the guest checks it out with a detached `HEAD`. It copies neither other branches nor changes that nobody has committed.

## The first instance only

**The guest fills a workspace once, before the first container starts.** Init containers already find the files there.

- **`status.workspace` records the start:** the commit, and the branch if there is one. The [patch](#the-patch) compares with that commit.
- **A later instance leaves the files alone.** It never clones or checks anything out.
- **If the first attempt stops in the middle, the next one starts over** on an empty disk. Once the files are complete, the guest's `init` writes a mark outside the workspace. Without the mark, it empties the disk.
- **An error here ends the instance before its first container.** It's `Failed`, with one of these reasons: `RepositoryRefused`, `RefNotFound`, `BranchNotFound`, `CommitNotFound`, or `WorkspaceFull`.
- **A workload from a snapshot has the files of the snapshot.** The server refuses a spec with both `fromSnapshot` and `workspace`.

## Other volumes inside it

**A container can mount other volumes at any path below `/workspace`.** They hide what's there. An example is a cache at `/workspace/node_modules`.

- **The mount comes after the clone,** and the guest creates the folder if the repository doesn't have it.
- **The files of such a volume are on its own disk.** What a snapshot or a new instance does with them follows from that volume, and not from the workspace.
- **The repository has to ignore the path.** Otherwise `git status` shows the files of the volume, or shows hidden files as deleted. afakt doesn't edit `.gitignore`.

**If you need two or more repositories and none is the main one, leave out `workspace`.** Mount one `git` volume for each below the empty `/workspace`. The second RFC defines these volumes.

## The patch

The patch at the end of an instance covers the workspace only. For it, the guest reads the workspace's own disk, so other volumes inside don't change the patch, even if they hide files that Git tracks. Changes in another `git` volume leave through the [output](../workloads/input-output.md) or a push.

An empty start has no commit to compare with. Then the files leave as an archive, as planned for work without a repository.

## Deletion

**A delete of a workload deletes all its disks, and the workspace with them.** A delete of a task or conversation includes its workload.

`afakt workload delete` asks first in a terminal, and says that the workspace goes too. `--force` skips the question. The option `--discard` goes.

**A delete can take a [snapshot](../workloads/snapshots.md) first:** `afakt workload delete ID --snapshot`, or `snapshot: true` in the request.

1. The server ends the instance, if one runs, and waits for its last save.
2. It takes the snapshot, and the answer has the snapshot's ID.
3. It deletes the workload once the snapshot is `Stored`.

If the snapshot fails, the workload stays, and the caller learns why. The snapshot remains for [its usual time](../workloads/storage.md#deletion-by-age), unless the caller gives another. To go on with the files, start a new workload from it.

Deletion by age takes no snapshot.

## Prebuilt workspaces, later

A prebuilt workspace is a prepared disk with a clone and perhaps a build. **It only makes a start faster.** `git` already says which files the caller wants. The server can look for a prebuilt disk of the same repository, and the guest then fetches what's missing and ends with the same files as after a clone. The fields here can stay the same. Prebuilt workspaces get a design and an object of their own.

## What goes

| On `main` or planned there | What happens |
| --- | --- |
| The workspace as an object, with an ID, states, and a record of its own | Dropped |
| A workspace that remains after its workload, and `--discard` | Dropped. A delete can take a snapshot first |
| A new workload that takes over an earlier workspace | Dropped. It starts from a snapshot |
| `workspace.checkout` and `workspaceDiff` in the guest's API | Replaced by operations that fit this page |
| User 1000 as the fixed owner of `/workspace` | Replaced by the user of the default container |
| `repository` in a launch, and the script that copies a repository in | Replaced by `workspace.folder` |
| Workspace images, and their build | Wait for the design of prebuilt workspaces |

Each build removes the old part in the same change.

## Order of the builds

1. The volume with its owner, its link, and an empty start.
2. `folder`, in place of today's copy, and the record of the start.
3. The patch from the workspace's disk.
4. `git` for public repositories, then for private ones once brokering works.
5. Volumes inside the workspace, with the second RFC.
6. The snapshot before a delete, once snapshots exist.
