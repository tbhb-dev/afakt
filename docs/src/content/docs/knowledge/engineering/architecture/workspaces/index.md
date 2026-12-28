---
type: Index
title: Workspace architecture
description: How a workspace differs from a workload and from a disk, and its life from creation to deletion.
status: draft
updated: "2026-12-28"
tags: [afakt, workspaces, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workspace architecture

A **workspace** is the files that afakt keeps for a piece of work after its workload ends: `/workspace`, `/output`, and the home folder of the run user. It's a resource with an ID of its own. A workload has it attached for a while, and a later workload can go on with it, also on another host. These pages describe the planned design. [On main](#on-main) says what the code does today. [RFC 0001](../../../rfcs/0001-workload-storage/index.md) settled the disks and their sizes, and these pages build on it.

| Page | Covers |
| --- | --- |
| [Contents](contents.md) | Where a workspace's files come from: nothing, a repository, or a workspace image. How afakt builds and publishes images, how a workload fills a workspace, and how changes come back out as a patch and an archive |
| [Suspend and resume](suspend-and-resume.md) | What afakt saves when nobody uses a workspace, where it keeps it, how it encrypts it, disk generations, when another host may resume it, and what's lost |
| [Trust](trust.md) | What a hostile guest can do with a workspace, and why the host never mounts or reads the file system on a disk that a guest wrote |

## Compared with other parts

| Part | Meaning | Relation to a workspace |
| --- | --- | --- |
| [Workload](../workloads/model.md) | One virtual machine with its containers, from placement to termination | It has at most one workspace, and each workspace has at most one live workload. The workspace stays after the workload ends |
| Disk | One file on the host, and a block device in the guest | A workspace has two writable disks, workspace and home, and can sit on a read-only workspace image. The workload attaches and mounts them |
| Repository | A Git repository on a forge, or in a folder on the person's computer | A workspace can start from one commit of it. It never pushes there, and its changes leave as a patch |
| Workspace image | A read-only disk with a prepared checkout of one commit | Any number of workspaces can start from one image. A workspace never changes its image |
| [Agent session](../../../terms/agent-session.md) | An agent's conversation | Its files are in the home folder, so they last as long as the workspace. The design for agents describes the session itself |

## Workloads and workspaces

A workspace has files in a workload's disks only while somebody works in it. Still, each side knows only its own part:

- **A workload knows that it has disks and mounts.** It knows each disk's role, size, identity, and whether it's read-only, and where the guest mounts it. It attaches, syncs, and unmounts disks, and a confirmed save tells it that the files are safe. It never decides anything by what's on a disk.
- **A workspace knows what's on its disks, and what remains after a workload.** It knows where the files came from, the start commit, the image under them, the disk generation, the data key, and where the stored copies are. It decides which mode a fill takes, when to suspend, and where a resume may run.

They have to know each other at these points (proposed):

| Point | The workload | The workspace | Why both |
| --- | --- | --- | --- |
| Disks | Attaches and mounts the files that it gets, after a check of their identity and size | Supplies its two disks, and the digest of its image | Only the workspace knows which copy is the newest |
| [Filling](contents.md#filling) | Sends `workspace.populate` with a time limit. After an error, it destroys the machine | Picks the mode, the image, the start commit, and the generation | The mode follows from the workspace's past |
| [Save](suspend-and-resume.md#disk-generation) | Ends its processes, syncs, unmounts, and answers `shutdown` | Records the new generation after a confirmed save, and suspends only after one | A save that isn't confirmed can need a repair first |
| [Use](suspend-and-resume.md#auto-suspend-delay) | The supervisor, and later the server, measure the time since the last use | Suspends once the auto-suspend delay has passed | Only the workload knows what runs in it |
| One live workload | The database refuses a second live workload with the same workspace | Resumes only into a new workload | Copies of the files would drift apart |
| [Changes](contents.md#changes-that-come-out) | At its end, the supervisor gets the patch and the `/output` archive, and stores them unread | Says what the patch compares with, and keeps both | People read them without a virtual machine |
| Termination | `delete` ends the workload | Without `--discard`, it suspends. With it, it's deleted | One command acts on two resources |

**What remains after a workload, and who keeps it** (proposed):

| Item | Kept by | Why there |
| --- | --- | --- |
| The repository, the ref, the start commit, and the refs that the fill fetched | The workspace's record | The patch compares with the start commit |
| The digest of the workspace image | The workspace's record. It never changes | The changes only make sense on top of that image |
| The sizes of the workspace and home disks, and the CPU architecture | The workspace's record | Neither the disks nor the programs on them can change |
| The image that the home folder started from | The workspace's record, and `seed.json` on the disk | The record counts, because the guest can change the disk |
| The disk generation, the data key, the digests of the stored copies, and the worker that has a copy | The workspace's record | A resume checks the copy against them |
| The spec, with the digests of its container images | The record of the workspace's last workload | A resume creates the containers from it |
| The set of VM images | Nobody. A resumed workload gets the current set | The disks are plain ext4 |

## Life of a workspace

![A workspace starts in preparing. When the fill answers, it's attached. After the auto-suspend delay, or a delete that keeps the workspace, it moves to suspending, and to suspended once the copy is stored. A resume moves it to resuming, and to attached when the new workload is ready, or back to suspended if the resume fails. A delete of the workspace moves an attached or a suspended one to deleted. From preparing, it moves there when the workload ends before a fill succeeds. An attached workspace goes to lost with its workload, and a suspended one when no copy remains.](./lifecycle.d2)

| State | Meaning |
| --- | --- |
| `preparing` | afakt gets its image and makes its disks, and a workload fills it |
| `attached` | A workload has its disks, also an `exited` one |
| `suspending`, `resuming` | On the way |
| `suspended` | No workload has it. Its disks are in storage |
| `deleted` | Somebody deleted it. Final |
| `lost` | Its files no longer exist. Final, unless an operator restores an older copy |

- **A workspace comes with a workload.** `create` and a launch make a new one unless they name one. With `--repo` and `--ref`, it starts from that commit, and without them it's empty. A fill that fails gets a new machine and new disks. If the workload ends before a fill succeeds, afakt deletes the workspace, because it never had files (proposed).
- **It's `attached` from the answer of the fill.** It stays so while its workload is `exited`, because the disks are still on that host, and `start` boots a new virtual machine on them.
- **It's suspended after the [auto-suspend delay](suspend-and-resume.md#auto-suspend-delay),** or by `afakt workload delete` without `--discard`. The workload terminates, and the disks go into storage. [Termination](../workloads/lifecycle.md#termination) has the workload's side.
- **A resume creates a new workload,** with a new ID. Each workload is a new virtual machine, so nothing that was in memory comes back.
- **`afakt workspace delete` deletes it,** and so does a [termination](../workloads/lifecycle.md#termination) that discards the workspace. A delete refuses with `workload-busy` while a launch runs, and with `workspace-busy` while the workspace is `suspending` or `resuming`. It deletes the data key too. Without the key, nobody can read a stored copy.
- **It's `lost` when its files no longer exist.** An `attached` workspace goes to `lost` with its workload (proposed), because a stored copy would be behind the agent's conversation. A suspended one goes there when no worker and no registry has its disks anymore. afakt never falls back to an older copy by itself. An operator can restore one as a new workspace (proposed).
- **A save that isn't confirmed stops a suspend.** The next `start` repairs the disks. If the lease or a `delete` ends the workload first, the workspace is `lost`.

Only a server has workspaces. With `--local`, the files belong to the workload, and `delete` removes them. The commands are `afakt workspace delete`, and `list` and `view` (proposed).

## How far along

| Part | State |
| --- | --- |
| A local workload's disk for `/workspace`. It starts empty or with a copied commit | On main |
| A workspace with an ID and a record that remains after its workload | Planned |
| The home disk, and its first contents from the image | Planned |
| Workspace images, their build, and filling a workspace from one | Planned |
| The patch and the `/output` archive at the end of a workload | Planned |
| Suspend and resume, with encrypted copies | Planned |
| A fill from an older image, with a fetch from the forge | Open, [question 1](#open-questions) |
| Another agent that takes over a workspace | Open, [question 4](#open-questions) |

## On main

This comes from reading the code:

- **A local workload has one disk for `/workspace`,** a copy of a blank template. The guest formats it at the first boot, once the host has checked that the copy has only zeros (`formatsWork` and `firstBoot` in `internal/adapter/outbound/vmprovider/main.go`). [Storage in a local workload](../../../../manual/explanation/workloads/storage.md) describes it for users.
- **`create --repo PATH` copies the checked-out commit into `/workspace`,** without its history. The host sends a Git bundle to a shell script in the guest, over `exec` (`internal/app/workload/repository.go`). There's no `workspace.populate` yet.
- **The spec has a field `Workspace`** with the digest of an artifact. With it, the workspace disk is a writable copy of that file from the folder of templates (`workTemplate` in `internal/adapter/outbound/vmprovider/images.go`). Only tests set the field. This design puts a read-only image under an overlay instead.
- **`delete` removes the disk with the workload.** The databases have a `workspaces` table, and `workloads` has a column `workspace_id`, but no code reads or writes either (`internal/adapter/outbound/store/*/migrations/0004_create_workspaces.up.sql`). The table has older names for some states, `parking`, `parked`, and `released`, and refuses `suspending`, `suspended`, and `deleted`.

## Open questions

1. **May a fill start from an older image, and fetch the rest from the forge?** An image of the exact commit is often missing, because a build takes minutes. The fetch then needs afakt's token, through the [forge's read route](trust.md#reading-from-the-forge), which would be its second use besides the builder. Recommendation: yes, from the newest image of the default branch only, and the fill runs the setup script again. Only without any image does afakt build one first. The other choice is a build for each new commit, which makes the first launch on a commit wait for the whole setup, and still needs the route for the refs that a launch fetches beside its commit.
2. **Does the encrypted form of a chunk stay the same when its content does?** Recommendation: yes, as in [the stored format](suspend-and-resume.md#the-stored-format). Random nonces would hide which parts changed. Then each suspend sends the whole disk, about 1.5 GB for a typical workspace. The format has to be final before people keep files in suspended workspaces.
3. **Does a worker refuse to start with unencrypted swap?** A copy of a data key on that disk would remain after the delete of the workspace, and open every stored copy. Recommendation: yes, with a setting to accept it. A warning would come too late, because the key could already be on the disk.
4. **May another agent take over a workspace?** A launch only claims a workload of its own agent, so another agent needs a new workload on the same workspace. That workload then runs what the first agent left there, such as harness settings. Recommendation: yes, but only when the caller gives the ID of the workspace. The records of the launches show each agent that had it, so the workspace's own record doesn't refer to a launch or an agent. The design for agents decides who may give the ID.
5. **Is the data key one for each workspace?** Earlier notes on the artifact cache speak of a data key for each session, from before workspaces had a name of their own. Its session disks are the two disks of today's workspace. Recommendation: one key for each workspace, as [the key](suspend-and-resume.md#the-key) proposes. Then a delete of the workspace makes every copy unreadable. A key for each agent session would need a new key whenever another session uses the workspace.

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

These pages also describe approved requirements:

- [One resume at a time](../../../../../../requirements/server/one-resume.yaml)
- [Files from the last save](../../../../../../requirements/worker/resume-with-files.yaml)
- [Disks until the copy is safe](../../../../../../requirements/worker/disks-until-saved.yaml)
- [A delete keeps the workspace](../../../../../../requirements/command-line-tool/workload-commands/delete-command/delete-keeps-workspace.yaml)
- [The changed files](../../../../../../requirements/command-line-tool/workload-commands/changed-files.yaml)
- [A copy of a local repository](../../../../../../requirements/command-line-tool/workload-commands/copy-repository-in.yaml)

**Constraints:** [AES in Galois/Counter Mode (GCM) never repeats a nonce under one key](../../../../../../constraints/aes-gcm-unique-nonce.yaml). It shapes the [stored format](suspend-and-resume.md#the-stored-format).

**Needs:** none. The existing needs already cover what a workspace is for, such as work that keeps running, and finished work that people can trust.

**Systems:** none. The server, the worker, the supervisor, and the workload carry out the requirements. A workspace is a record with its disks.

**Faults,** as rows until the code exists. The step of the build that adds the code adds the page:

| Fault | Leads to | Handled by | Response | Severity | Probability | Criticality |
| --- | --- | --- | --- | --- | --- | --- |
| A fill fails or runs out of time | Can't start | Supervisor | Fail. It destroys the virtual machine and never uses the new disks again | 2 | 2 | 4 |
| The setup script fails during a fill | Work blocked | Workload | None. The report says so, and the launch goes on | 1 | 3 | 3 |
| The build of a workspace image fails | Can't start | Server | Fail. It publishes nothing, the last image stays, and a build on demand fails its launch | 2 | 3 | 6 |
| The worker stops while it packs | Not cleaned up | Worker | Retry. The plain disks are still there, and the next worker packs them | 2 | 2 | 4 |
| A stored copy fails a check | Can't start | Worker | Retry with the server's registry, and then fail. The workspace stays `suspended` | 3 | 1 | 3 |
| No worker and no registry has the stored disks | Work lost | Server | Fail. The workspace is `lost` | 4 | 1 | 4 |
| Somebody deleted the workspace image under a suspended workspace | Work lost | Server | Fail. The workspace can't resume | 4 | 1 | 4 |
| No worker has the workspace's CPU architecture | Work blocked | Server | Fail with `platform-mismatch`. The workspace stays `suspended` | 2 | 2 | 4 |
| A worker's host swaps to a disk without encryption | Exposed | Worker | Stop. The worker doesn't take any data keys | 2 | 1 | 2 |

Existing faults that get another result with workspaces: after [the last save fails](../../faults/last-save-fails.md), afakt doesn't suspend. With [a locked keychain](../../faults/keychain-locked.md), suspends and resumes wait.

**Alarms,** with the fields of [alarm definitions](../alarms/definitions.md), as a proposal:

| Alarm | `level` | `faults` | `after` | `agent-time` | `agent-tries` | `actions` | `ends-when` | `procedure` |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| A workspace has no files left | `today` | No stored disks, image deleted | 0 | `2h` | 1 | Look for another copy | The operator has restored or deleted the workspace | `workspace-lost` |
| Suspends wait | `today` | The worker stops while packing, `keychain-locked` | `1h` | `4h` | 3 | Repeat the suspend, pause the worker | No workspace has waited for its suspend for more than 1 hour | `suspend-stuck` |
| A stored copy failed its checks | `today` | A stored copy fails a check | 0 | `4h` | 1 | Compare the copies in the cache and in the registry | The next resume of that workspace passes its checks | `stored-copy-damaged` |
