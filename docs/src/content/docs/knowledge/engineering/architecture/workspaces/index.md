---
type: Index
title: Workspace architecture
description: How a workspace differs from a workload and from a disk, and its life from creation to deletion.
status: draft
updated: "2026-12-29"
tags: [afakt, workspaces, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workspace architecture

A **workspace** is the files that afakt keeps for a piece of work after its workload ends: `/workspace`, `/output`, and the home folder of the run user. It's a resource with an ID of its own. **A repository is an optional source of the files.** A [workspace without a repository](contents.md#a-workspace-without-a-repository) is a kind of its own, and the workspace's record says whether it has one. A workload has it attached for a while, and a later workload can go on with it, also on another host. These pages describe the planned design. [On main](#on-main) says what the code does today. [RFC 0001](../../../rfcs/0001-workload-storage/index.md) settled the disks and their sizes, and these pages build on it.

| Page | Covers |
| --- | --- |
| [Contents](contents.md) | Where a workspace's files come from: nothing, a repository, or a workspace image. How afakt builds and publishes images, how a workload hydrates a workspace, and how changes come back out as a patch and an archive. Also what's different in a workspace without a repository |
| [Suspend and resume](suspend-and-resume.md) | What afakt saves when nobody uses a workspace, where it keeps it, how it encrypts it, disk generations, when another host may resume it, and what's lost |
| [Trust](trust.md) | What a hostile guest can do with a workspace, and why the host never mounts or reads the file system on a disk that a guest wrote |

## The first part

**The first part is what one real build of afakt's own repository needs** (proposed). It's small. An agent changes the code and runs the checks in one launch on one worker, which starts from a copied commit and today's agents' image, and the caller then gets the change as a patch. Workspaces with an ID, home disks, and workspace images are [later](#how-far-along), like the rest of these pages.

- [The toolchain](contents.md#the-toolchain-of-a-build) comes from the repository's setup script, which the agent runs. Each launch builds from an empty cache.
- [Disk and memory](contents.md#disk-and-memory-for-a-build) stay as a local workload has them today.
- [The patch](contents.md#the-patch-in-the-first-part) comes from the guest at the end of the workload, and the server keeps it.
- It doesn't depend on [the open question](contents.md#open-question).
- Agent builds use Git, so it only covers work that starts in a commit. [Workspaces without a repository](#after-the-first-part) come next.

### Order of the pull requests

First comes [the trial of a cold build](contents.md#the-toolchain-of-a-build), which needs a Mac and no code. Each pull request is meant to add at most 400 lines of code, tests included. Nobody has measured these estimates.

| # | Pull request | Layer | Waits for |
| --- | --- | --- | --- |
| 1 | `workspaceDiff` in the guest, the host's call for it, and the [transfer tunnel](../workloads/vm-control-api.md#tunnels) that the call needs | Workloads | Nothing |
| 2 | The worker gives the supervisor the ID of the copy's commit, and the supervisor keeps the patch at the end of a workload that started in a commit | Workloads | 1 |
| 3 | The worker sends the patch, the server stores it, and [the end of the start](../workloads/scheduling.md#the-end-of-a-start) refers to it | Workloads | 2, and parts 2 and 3 of [the split](../workloads/scheduling.md#the-split) |
| 4 | The agent's result gets the field `patch` with a route, and two new reasons. That's [step 6](../agents/spec/steps.md#steps) of the agent design | Agents | 3, and step 4 of the agent design, which ends the split |

Names, types, and error codes that these pages don't settle are up to the pull request that needs them.

A change to the agents' image follows only if the trial finds a need for one. It doesn't wait for the rows above. No pull request of the workloads layer waits for one of the agents layer. An agent's build runs from start to end after the fourth. Until then, a person can build in a local workload and [take the work out](../../../../manual/guides/workloads/take-work-out.md) by hand.

### After the first part

**[Workspaces without a repository](contents.md#a-workspace-without-a-repository) come right after it** (proposed). An agent can already run without a repository. What's missing is a way to read afterward what it made.

The first part doesn't have to prepare anything for this. Workspaces don't have a record there, and in the spec of a workload, `repository` is optional already. From that field, the supervisor knows whether to call for a patch, or for an archive of the files because there's no commit to compare with. Once workspaces have a record, `repository` is [optional there too](contents.md#the-kind-of-a-workspace).

| # | Pull request | Layer | Waits for |
| --- | --- | --- | --- |
| 5 | `workspace.archive` in the guest, and the host's call for it | Workloads | 1 |
| 6 | The supervisor keeps the archive at the end of a workload without a repository. The worker sends it, and the server stores it, with more room in the content store | Workloads | 3 and 5 |
| 7 | The agent's result gets the field `workspace_files` with a route, and two new reasons. That's [step 10](../agents/spec/steps.md#steps) of the agent design | Agents | 4 and 6 |
| 8 | A command of `afakt` that unpacks the archive for a person, with a test for each of [its rules](trust.md#unpacking-for-a-person) | Agents | 7 |

The limit of 400 lines holds for these too, and nobody has measured them either. The calls for `/output` and for a person's copies aren't in the table. When somebody builds them, they [leave out the same entries](contents.md#entries-that-stay-out) as the fifth pull request.

## Compared with other parts

| Part | Meaning | Relation to a workspace |
| --- | --- | --- |
| [Workload](../workloads/model.md) | One virtual machine with its containers, from placement to termination | It has at most one workspace, and each workspace has at most one live workload. The workspace stays after the workload ends |
| Disk | One file on the host, and a block device in the guest | A workspace has two writable disks, workspace and home, and can sit on a read-only workspace image. The workload attaches and mounts them |
| Repository | A Git repository on a forge, or in a folder on the person's computer | A workspace can start from one commit of it, or have none. It never pushes there, and its changes leave as a patch. A repository that an agent clones into a workspace is only files to afakt |
| Workspace image | A read-only disk with a prepared checkout of one commit | Any number of workspaces can start from one image. A workspace never changes its image |
| [Agent session](../../../terms/agent-session.md) | An agent's conversation | Its files are in the home folder. The server saves them for the agent's [next launch](../agents/spec/later-launches.md#home-folder). The design for agents describes the session itself |

## Workloads and workspaces

A workspace has files in a workload's disks only while somebody works in it. Still, each side knows only its own part:

- **A workload knows that it has disks and mounts.** It knows each disk's role, size, identity, and whether it's read-only, and where the guest mounts it. It attaches, syncs, and unmounts disks, and a confirmed save tells it that the files are safe. It never decides anything by what's on a disk.
- **A workspace knows what's on its disks, and what remains after a workload.** It knows whether it has a repository, and then the start commit and the image under the files. It also knows the disk generation, the data key, and where the stored copies are. It decides which mode a hydration takes, when to suspend, and where a resume may run.

They have to know each other at these points (proposed):

| Point | The workload | The workspace | Why both |
| --- | --- | --- | --- |
| Disks | Attaches and mounts the files that it gets, after a check of their identity and size | Supplies its two disks, and the digest of its image if it has one | Only the workspace knows which copy is the newest |
| [Hydration](contents.md#hydration) | Sends `workspace.hydrate` with a time limit. After an error, it destroys the machine | Picks the mode and the generation, and with a repository also the image and the start commit | The mode follows from the workspace's past |
| [Save](suspend-and-resume.md#disk-generation) | Ends its processes, syncs, unmounts, and answers `shutdown` | Records the new generation after a confirmed save, and suspends only after one | A save that isn't confirmed can need a repair first |
| [Use](suspend-and-resume.md#auto-suspend-delay) | The supervisor, and later the server, measure the time since the last use | Suspends once the auto-suspend delay has passed | Only the workload knows what runs in it |
| One live workload | The database refuses a second live workload with the same workspace | Resumes only into a new workload | Copies of the files would drift apart |
| [Changes](contents.md#changes-that-come-out) | At its end, the supervisor gets the `/output` archive, and the patch or [the archive of the files](contents.md#the-archive-of-the-files). It stores them unread | Says whether it has a repository, and what the patch compares with. It keeps what the supervisor got | People read them without a virtual machine |
| Termination | `delete` ends the workload | Without `--discard`, it suspends. With it, it's deleted | One command acts on two resources |

**What remains after a workload, and who keeps it** (proposed):

| Item | Kept by | Why there |
| --- | --- | --- |
| Whether it has a repository. If so, also the repository, the ref, the start commit, and the refs that the hydration fetched | The workspace's record, from its creation | The patch compares with the start commit. What a guest wrote doesn't change the kind |
| The digest of the workspace image, if it has one | The workspace's record. It never changes | The changes only make sense on top of that image |
| The sizes of the workspace and home disks, and the CPU architecture | The workspace's record | Neither the disks nor the programs on them can change |
| The image that the home folder started from | The workspace's record, and `seed.json` on the disk | The record counts, because the guest can change the disk |
| The disk generation, the data key, the digests of the stored copies, and the worker that has a copy | The workspace's record | A resume checks the copy against them |
| The spec, with the digests of its container images | The record of the workspace's last workload | A resume creates the containers from it |
| The set of VM images | Nobody. A resumed workload gets the current set | The disks are plain ext4 |

## Life of a workspace

![A workspace starts in preparing. When the hydration answers, it's attached. After the auto-suspend delay, or a delete that keeps the workspace, it moves to suspending, and to suspended once the copy is stored. A resume moves it to resuming, and to attached when the new workload is ready, or back to suspended if the resume fails. A delete of the workspace moves an attached or a suspended one to deleted. From preparing, it moves there when the workload ends before a hydration succeeds. An attached workspace goes to lost with its workload, and a suspended one when no copy remains.](./lifecycle.d2)

| State | Meaning |
| --- | --- |
| `preparing` | afakt gets its image and makes its disks, and a workload hydrates it |
| `attached` | A workload has its disks, also an `exited` one |
| `suspending`, `resuming` | On the way |
| `suspended` | No workload has it. Its disks are in storage |
| `deleted` | Somebody deleted it. Final |
| `lost` | Its files no longer exist. Final, unless an operator restores an older copy |

- **A workspace comes with a workload.** `create` and the creation of an agent make a new one unless they name one. With `--repo` and `--ref`, it starts from that commit. Without them, it has no repository and starts empty. A hydration that fails gets a new machine and new disks. If the workload ends before a hydration succeeds, afakt deletes the workspace, because it never had files (proposed).
- **It's `attached` once the hydration has answered.** It stays so while its workload is `exited`, because the disks are still on that host, and `start` boots a new virtual machine on them.
- **It's suspended after the [auto-suspend delay](suspend-and-resume.md#auto-suspend-delay),** or by `afakt workload delete` without `--discard`. The workload terminates, and the disks go into storage. [Termination](../workloads/lifecycle.md#termination) has the workload's side.
- **A resume creates a new workload,** with a new ID. Each workload is a new virtual machine, so nothing that was in memory comes back.
- **`afakt workspace delete` deletes it,** and so does a [termination](../workloads/lifecycle.md#termination) that discards the workspace. A delete refuses with `workload-busy` while a launch runs, and with `workspace-busy` while the workspace is `suspending` or `resuming`. It deletes the data key too. Without the key, nobody can read a stored copy.
- **It's `lost` when its files no longer exist.** An `attached` workspace goes to `lost` with its workload (proposed), because a stored copy would be behind the agent's conversation. A suspended one goes there when no worker and no registry has its disks anymore. afakt never falls back to an older copy by itself. An operator can restore one as a new workspace (proposed).
- **Another agent can take over a workspace** only when the caller gives the workspace's ID. Its launch needs a new workload on that workspace. It gets `/workspace` only, with a new home disk from the image and an empty `/output` (proposed). The first agent's drafts stay in the results of its launches.
- **A home folder never goes to another agent,** because it holds the harness's settings, hooks, and conversations. Hooks run before the first turn, so a hostile first agent could run code with the rights of the second. A reviewer would also get the maker's context. Each launch of the same agent gets a new one too. A person's workload without an agent keeps its home folder.
- **The launch records show which agent had the workspace last,** and so which case applies. The workspace's own record doesn't refer to a launch or an agent. It keeps one home disk, so the first agent's home folder is gone once afakt stores the next generation.
- **A save that isn't confirmed stops a suspend.** The next `start` repairs the disks. If the lease or a `delete` ends the workload first, the workspace is `lost`.

Only a server has workspaces. With `--local`, the files belong to the workload, and `delete` removes them. The commands are `afakt workspace delete`, and `list` and `view` (proposed).

## Workflows

In afakt's first design, workspaces had workflows of their own. These pages keep what they did, but don't design their states, activities, and faults in Temporal yet. That comes with the step that builds each of them.

| Earlier workflow | Now |
| --- | --- |
| `ParkWorkload` | The [suspend](suspend-and-resume.md#suspend). The guest saves its disks at the end of each workload now, so a suspend is work for the host alone |
| `WorkspaceBuild` | The [build of a workspace image](contents.md#the-build). As before, there's one build for each commit and CPU architecture. The first design also dropped a waiting build when the branch got a newer commit, and these pages don't decide that yet |

## How far along

| Part | State | When, and what it waits for |
| --- | --- | --- |
| A local workload's disk for `/workspace`. It starts empty or with a copied commit | On main | The first part builds on it |
| The patch at the end of a workload | [`workspaceDiff`](../workloads/vm-control-api.md#workspacediff) is on main, and nothing calls it yet | [First part](#the-first-part) |
| Workspaces without a repository, and the archive of their files | Planned | Next, [after the first part](#after-the-first-part). It waits for the way that the patch takes to the server |
| A folder or an archive as the source of a workspace | [Not at first](contents.md#other-sources) | Later. It waits for work that a copy into the workspace doesn't cover |
| The `/output` archive, `workspaceStatus`, launch trees, commits as patches, and a command that lists [what changed](../../../../../../requirements/command-line-tool/workload-commands/changed-files.yaml) | Planned | Later. The archive waits for declared drafts of the agent design, and launch trees for a second launch |
| A workspace with an ID and a record that remains after its workload | Planned | Later. It waits for a second workload that needs the same files, such as a [later launch](../agents/spec/later-launches.md) or a resume |
| The home disk, and its first contents from the image | Planned | Later. It waits for workspaces. A build doesn't need a saved home folder. Its own is on the scratch disk |
| Suspend and resume, with encrypted copies | Planned | Later. It waits for workspaces, the home disk, a final [stored format](suspend-and-resume.md#the-stored-format), and the workspace's key in the secret store |
| Another agent that takes over a workspace | Planned | Later. It waits for workspaces with a home disk, and [step 9](../agents/spec/steps.md#steps) of the agent design |
| Workspace images, their build, and hydrating a workspace from one | Planned | Later. It waits for the trial to show that a cold build is too slow, and for builder workloads |
| Attaching a published image to a virtual machine that already runs | Planned | Later. It waits for workspace images and a [warm pool](../workloads/lifecycle.md#warm-pool). It stays the primary way then |
| A hydration from an older image, with a fetch from the forge | [Open](contents.md#open-question) | Later. It waits for the operator's answer, and for workspace images |

## On main

This comes from reading the code:

- **A local workload has one disk for `/workspace`,** a copy of a blank template. The guest formats it at the first boot, once the host has checked that the copy has only zeros (`formatsWork` and `firstBoot` in `internal/adapter/outbound/vmprovider/main.go`). [Storage in a local workload](../../../../manual/explanation/workloads/storage.md) describes it for users.
- **`create --local --repo PATH` copies the checked-out commit into `/workspace`,** with its history, and leaves `HEAD` detached. The host sends a Git bundle to a shell script in the guest, over `exec` (`internal/app/workload/repository.go`). There's no `workspace.hydrate` yet.
- **`delete` removes the disk with the workload.** The database has no table for workspaces. Nothing used the old one, and `internal/adapter/outbound/store/*/migrations/0019_drop_unused_tables.up.sql` drops it.

## Draft records

These records belong to this design, and all have the status `draft`.

**Requirements:**

- [The server suspends an unused workspace](../../../../../../requirements/server/suspend-unused-workspace.yaml) after the auto-suspend delay.
- [The worker encrypts a workspace's disks](../../../../../../requirements/worker/encrypt-before-leaving.yaml) before they leave the computer.
- [The worker refuses a stored copy](../../../../../../requirements/worker/check-stored-copy.yaml) whose generation, number of chunks, or size differs from the record.
- [The server deletes the data key](../../../../../../requirements/server/delete-workspace-key.yaml) with the workspace.
- [The server refuses to delete a busy workspace](../../../../../../requirements/server/delete-busy-workspace.yaml).
- [The server keeps each workspace image](../../../../../../requirements/server/keep-workspace-images.yaml) that a workspace started from.
- [The worker doesn't publish an image](../../../../../../requirements/worker/no-image-after-tracked-change.yaml) when the setup script changed a file that Git tracks.
- [afakt reads a guest's disk only as bytes](../../../../../../requirements/disks-read-as-bytes.yaml), and never its file system.
- [The supervisor keeps a patch](../../../../../../requirements/supervisor/patch-at-end.yaml) at the end of a workload that started in a commit (first part).
- [The supervisor drops a patch](../../../../../../requirements/supervisor/no-part-of-a-patch.yaml) that it doesn't get as a whole (first part).
- [The worker keeps a patch](../../../../../../requirements/worker/patch-until-stored.yaml) until the server has stored it (first part), and later an archive of the files too.
- [The server gives the patch](../../../../../../requirements/server/patch-after-the-workload.yaml) of an ended launch, also after a `delete` of the workload (first part).
- [The server goes only by its own record](../../../../../../requirements/server/repository-from-the-record.yaml) for whether a workspace has a repository.
- [The server refuses a Git operation](../../../../../../requirements/server/no-git-without-repository.yaml) in a workspace without a repository.
- [The supervisor keeps the files](../../../../../../requirements/supervisor/files-at-end.yaml) of a workspace without a repository at the end of a workload.
- [The supervisor drops an archive of them](../../../../../../requirements/supervisor/no-part-of-the-files.yaml) that it doesn't get as a whole.
- [The workload leaves each repository's own folder out](../../../../../../requirements/workload/no-repository-in-archive.yaml) of that archive.
- [The workload leaves out what afakt refuses to unpack](../../../../../../requirements/workload/only-what-unpacks.yaml) from each archive, and reports the number of those entries.
- [A copy to a person's computer](../../../../../../requirements/command-line-tool/workload-commands/copy-files-out.yaml) lacks those entries, and the command says so. It's a draft again, because this exception changed its sentence.
- [afakt unpacks a guest's archive](../../../../../../requirements/unpack-into-a-new-folder.yaml) for a person only into a new folder, and refuses whatever could leave it.
- [The web UI shows a guest's file](../../../../../../requirements/server/web-files-as-text.yaml) only as text or as a download.

These pages also describe approved requirements:

- [One resume at a time](../../../../../../requirements/server/one-resume.yaml)
- [Files from the last save](../../../../../../requirements/worker/resume-with-files.yaml)
- [Disks until the copy is safe](../../../../../../requirements/worker/disks-until-saved.yaml)
- [A delete keeps the workspace](../../../../../../requirements/command-line-tool/workload-commands/delete-command/delete-keeps-workspace.yaml)
- [The changed files](../../../../../../requirements/command-line-tool/workload-commands/changed-files.yaml)
- [A copy of a local repository](../../../../../../requirements/command-line-tool/workload-commands/copy-repository-in.yaml)

**Constraints:** [AES in Galois/Counter Mode (GCM) never repeats a nonce under one key](../../../../../../constraints/aes-gcm-unique-nonce.yaml). It shapes the [stored format](suspend-and-resume.md#the-stored-format). [Git leaves the files of a nested repository out of a diff](../../../../../../constraints/git-nested-repository.yaml). It shapes [the patch](contents.md#the-patch). [Git takes a folder for a repository by what's in it](../../../../../../constraints/git-repository-by-content.yaml), and not only by its name. It shapes [the archive of the files](contents.md#the-archive-of-the-files).

**Needs:** none. The existing needs already cover what a workspace is for, such as work that keeps running, and finished work that people can trust.

**Systems:** none. The server, the worker, the supervisor, and the workload carry out the requirements. A workspace is a record with its disks.

**Faults,** as rows until the code exists. The step of the build that adds the code adds the page:

| Fault | Leads to | Handled by | Response | Severity | Probability | Criticality |
| --- | --- | --- | --- | --- | --- | --- |
| A hydration fails or runs out of time | Can't start | Supervisor | Fail. It destroys the virtual machine and never uses the new disks again | 2 | 2 | 4 |
| The setup script fails during a hydration | Work blocked | Workload | None. The report says so, and the launch goes on | 1 | 3 | 3 |
| The build of a workspace image fails | Can't start | Server | Fail. It publishes nothing, the last image stays, and a build on demand fails its launch | 2 | 3 | 6 |
| The worker stops while it packs | Not cleaned up | Worker | Retry. The plain disks are still there, and the next worker packs them | 2 | 2 | 4 |
| A stored copy fails a check | Can't start | Worker | Retry with the server's registry, and then fail. The workspace stays `suspended` | 3 | 1 | 3 |
| No worker and no registry has the stored disks | Work lost | Server | Fail. The workspace is `lost` | 4 | 1 | 4 |
| Somebody deleted the workspace image under a suspended workspace | Work lost | Server | Fail. The workspace can't resume | 4 | 1 | 4 |
| No worker has the workspace's CPU architecture | Work blocked | Server | Fail with `platform-mismatch`. The workspace stays `suspended` | 2 | 2 | 4 |
| A worker's host swaps to a disk without encryption | Exposed | Worker | Stop. The worker doesn't take any data keys | 2 | 1 | 2 |

The rows on the setup script and on workspace images only concern a workspace with a repository.

**Faults of the first part,** as rows in the same way. The rows on the patch only concern a workload that starts in a commit:

| Fault | Leads to | Handled by | Response | Severity | Probability | Criticality |
| --- | --- | --- | --- | --- | --- | --- |
| The guest stops or hangs while it makes or sends the patch | Work lost | Supervisor | Fail. It drops what arrived, and the launch has `patch-missing` | 3 | 2 | 6 |
| The patch is over 8 MiB | Work lost | Supervisor | Fail with `patch-too-large` | 3 | 1 | 3 |
| Git can't make the patch, because the agent removed the objects of the start commit, or filled the scratch disk | Work lost | Supervisor | Fail with `patch-missing` | 3 | 1 | 3 |
| The server can't store the patch, because it's down or its content store is full | Work blocked | Worker | Retry. The worker keeps the patch | 2 | 2 | 4 |
| The setup and the build don't fit into the launch's time limit | Work blocked | Supervisor | Fail. The launch is `timed-out`, with its patch | 2 | 3 | 6 |
| A build uses up the guest's memory | Work blocked | Workload | None. The guest's kernel ends a program of the container, and the agent sees that | 2 | 2 | 4 |

**Faults of a workspace without a repository,** also as rows:

| Fault | Leads to | Handled by | Response | Severity | Probability | Criticality |
| --- | --- | --- | --- | --- | --- | --- |
| The guest stops or hangs while it makes or sends the archive of the files | Work lost | Supervisor | Fail. It drops what arrived, and the launch has `workspace-files-missing` | 3 | 2 | 6 |
| The archive of the files is over 256 MiB | Work lost | Supervisor | Fail with `workspace-files-too-large` | 3 | 2 | 6 |
| The server can't store the archive, because it's down or its content store is full | Work blocked | Worker | Retry. The worker keeps the archive | 2 | 3 | 6 |
| The archive lacks an agent's commits in a repository inside, because nobody pushed them | Work lost | Workload | None. The files are in the archive, and the report has the number of such commits | 2 | 3 | 6 |
| An archive has an entry that the rules for unpacking forbid | Work blocked | Agent commands | Stop. The command deletes the new folder and names the entry. The archive stays on the server | 2 | 1 | 2 |

For a download that fails during the setup, see [Destination unreachable](../../faults/destination-unreachable.md).

Existing faults that get another result with workspaces: after [the last save fails](../../faults/last-save-fails.md), afakt doesn't suspend. With [a locked keychain](../../faults/keychain-locked.md), suspends and resumes wait.

**Alarms,** with the fields of [alarm definitions](../alarms/definitions.md), as a proposal:

| Alarm | `level` | `faults` | `after` | `agent-time` | `agent-tries` | `actions` | `ends-when` | `procedure` |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| A workspace has no files left | `today` | No stored disks, image deleted | 0 | `2h` | 1 | Look for another copy | The operator has restored or deleted the workspace | `workspace-lost` |
| Suspends wait | `today` | The worker stops while packing, `keychain-locked` | `1h` | `4h` | 3 | Repeat the suspend, pause the worker | No workspace has waited for its suspend for more than 1 hour | `suspend-stuck` |
| A stored copy failed its checks | `today` | A stored copy fails a check | 0 | `4h` | 1 | Compare the copies in the cache and in the registry | The next resume of that workspace passes its checks | `stored-copy-damaged` |
| A patch, or later an archive of the files, waits for the server (first part) | `today` | The server can't store the patch or the archive | `1h` | `4h` | 3 | Check the server's content store, and restart the server | None has waited for more than 1 hour | `patch-stuck` |
