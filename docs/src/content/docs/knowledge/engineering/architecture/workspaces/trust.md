---
type: Architecture
title: Workspace trust
description: What a hostile guest can do with a workspace, and why the host never reads the file system on a disk that a guest wrote.
x-afakt-id: 01mayhcxmwet7b7919fj7vw96f
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-5
  at: "2026-12-28T14:38:15Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code:2.1.358
      model: anthropic:claude-opus-5-5
      at: "2026-12-28T14:38:15Z"
tags: [afakt, workspaces, architecture, security]
sidebar: {order: 3}
x-afakt-relations:
  describes:
    - ../../../../../../requirements/disks-not-mounted.yaml
    - ../../../../../../requirements/disks-read-as-bytes.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workspace trust

The security boundary is the virtual machine. A guest, or code from the repository, wrote everything in a workspace, so afakt treats it all as hostile. This page says what a hostile guest can do with its workspace, and what the host does so that the damage stays in that workspace. The [threat model](../../security/threat-model/index.md) has the assets, the controls, and the guarantees that it cites.

## In the first part

[The first part](index.md#the-first-part) keeps each trust rule of this page. A build there has less to attack. Workspace images, stored copies of disks, and fetches from the forge come later, so the attacks that need them don't exist yet.

The server now keeps the patch, and a hostile guest can put any text into it. A program that shows or applies it has to treat it like a change from a stranger. [Take work out of a local workload](../../../../manual/guides/workloads/take-work-out.md) does that.

## Attacks from a hostile guest

| It can | What happens | Why that's enough |
| --- | --- | --- |
| Write any bytes to its workspace and home disks, such as a crafted file system | Only a guest's kernel ever mounts the disks | The host never reads the file system ([below](#guest-disks-stay-unread-on-the-host)) |
| Fill its disks | Its own writes fail with `ENOSPC`. [Workspace full](../../faults/workspace-full.md) has the rest | The disks have fixed sizes, and a worker takes no new workloads with less than 10 GiB free |
| Lie in a report: the hydration, `workspaceStatus`, the nested repositories, the ignored files, the setup script | A misleading report about its own workload | The host doesn't base any decision outside the workload on them |
| Send a patch or an `/output` archive with anything in it | People and programs see what it sent | The host stops at its own limit while it reads. Whatever makes a commit applies the patch to its own copy of the repository, and review sees it |
| Leave files that run later, such as a shell profile, harness settings, or Git hooks | They run in the next workload of the same workspace | That workload has the same rights as this one. afakt's own Git steps turn hooks and `core.fsmonitor` off |
| Lose its files on purpose, or refuse to save | The save isn't confirmed, and afakt doesn't suspend | The workspace only harms itself |
| As a builder, export a crafted image | The kernel of each later guest of the repository mounts it | Those guests run the repository's own setup script anyway |

**A guest can't:**

- **Read another workspace.** Each workload gets only its own disks, and each disk only the one virtual machine that claimed it ([C3](../../security/controls/separate-disks.md)).
- **Push to the forge.** No host takes a push from a guest, and the workspace's repository has no remote.
- **Keep the forge's token.** The token never enters the guest ([Network credentials](../workloads/network-credentials.md#git)).
- **Bring back an older copy of its disks.** The host supplies the disks, and the [checks on a resume](suspend-and-resume.md#checks-on-a-resume) refuse an older generation.

## Guest disks stay unread on the host

The host never mounts or reads the file system on a disk that a guest wrote. That's guarantee [G3](../../security/guarantees/guest-disks-not-mounted.md), for the [workload disks](../../security/assets/workload-disks.md) and the [copy of a repository](../../security/assets/repository-copy.md) on them.

- **A file system is a complex format,** and its code runs in the kernel. A crafted file system can attack whoever mounts or parses it. In a guest, that's the guest's own kernel, inside the boundary. On the host, it's a way out of the guest.
- **A program that parses ext4 is open to the same attack,** such as a library that reads files from a disk image without a mount. It runs with the rights of the worker.
- **The host only handles bytes.** It copies disks, cuts them into chunks, compresses, encrypts, and hashes them, and adds or removes the description for Hyper-V. Before the first boot of a new disk, the host can check that it has only zeros, or that it's an exact copy of a template. Nothing that the guest wrote is ever in it then.
- **Everything else comes through the guest agent:** the patch, `/output`, the commands for files, and the report of the hydration. The host reads these as messages with limits, and never as a file system.
- **Without a virtual machine, there are only the stored results.** The patch and the `/output` archive from the end of the last workload are on the host. Anything else takes a `start` or a resume.

The rule leads to these choices:

| Instead of | afakt |
| --- | --- |
| Formatting a disk on the host | Copies a formatted template |
| Reading `/output` from the disk after the end | Asks the guest before the `shutdown` |
| Checking a stored copy by mounting it | Checks digests, the generation, the number of chunks, and the size |
| Mounting a workspace to repair it | Boots a virtual machine on it, which repairs the file system from its journal |

## Which images a workspace may start from

A workspace image is a disk that a builder guest made, with the output of the repository's setup script. The guests of later workloads mount it.

- **For its own commit only.** An image from a branch other than the default branch serves only workspaces whose start commit is that image's commit. Such a workspace would run the same setup script anyway.
- **Across commits, only from the default branch** (proposed). Its code passed review, and the setup script of an unreviewed branch can leave anything in the image. Whether an older image may serve at all is [the open question](contents.md#open-question).
- **By recorded digest, never by tag.** A hydration takes only a digest that the server recorded at the end of a build, and the worker checks it while it gets the image. A worker can't sign an image. The record takes the place of a signature (proposed).
- **Changes to tracked files stop the build.** A setup script that hid such a change from the check would put it in each later patch, where review sees it.

## Reading from the forge

Whether a hydration may fetch from the forge is [open](contents.md#open-question). If it may, it uses afakt's token through the route that [Network credentials](../workloads/network-credentials.md#git) describes. The workspace adds one rule to it: the guest's answer to `workspace.hydrate` comes after the fetch and before the setup script. The host closes the route when the answer arrives, so no code from the repository runs while it's open. `restart` and `resume` never open it.

## Stored copies

- **A registry can't read a stored copy.** It sees which chunks changed between two generations, and their sizes.
- **A registry can't swap, reorder, cut, or roll back a copy.** The [checks on a resume](suspend-and-resume.md#checks-on-a-resume) find each of them.
- **Deleting a workspace makes every copy unreadable,** because the server deletes the data key. That only holds if no copy of the key got onto a disk. To reduce that risk, a worker that handles keys turns off core dumps. It refuses a host with unencrypted swap, unless its configuration accepts that.
- **A worker's host can read the disks while a workload runs.** The host is on the trusted side. The disks there have only the encryption of the host's own disk.

## What depends on the guest behaving

- That the report of the hydration is true, such as the commit and the status of the setup script.
- That `workspaceStatus`, the ignored files, and the nested repositories are true.
- That `/output` holds what the agent wrote, and the patch what changed.

A hostile guest can fake each of them. The worst result is a misleading report about its own workload.
