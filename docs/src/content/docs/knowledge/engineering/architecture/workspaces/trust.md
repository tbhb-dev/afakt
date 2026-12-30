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
    - ../../../../../../requirements/server/repository-from-the-record.yaml
    - ../../../../../../requirements/unpack-into-a-new-folder.yaml
    - ../../../../../../requirements/server/web-files-as-text.yaml
    - ../../../../../../constraints/git-repository-by-content.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workspace trust

The security boundary is the virtual machine. A guest, or code from the repository, wrote everything in a workspace, so afakt treats it all as hostile. [Kept files and saved memory](../workloads/kept-files.md) says this for every disk that a workload keeps. This page says what a hostile guest can do with its workspace, and what the host does so that the damage stays in that workspace. The [threat model](../../security/threat-model/index.md) has the assets, the controls, and the guarantees that it cites.

## In the first part

[The first part](contents.md#the-first-part) keeps each trust rule of this page. A build there has less to attack. Workspace images, stored copies of disks, and fetches from the forge come later, so the attacks that need them don't exist yet.

The server now keeps the patch, and a hostile guest can put any text into it. A program that shows or applies it has to treat it like a change from a stranger. [Take work out of a local workload](../../../../manual/guides/workloads/take-work-out.md) does that.

## Attacks from a hostile guest

| It can | What happens | Why that's enough |
| --- | --- | --- |
| Write any bytes to its workspace and home disks, such as a crafted file system | Only a guest's kernel ever mounts the disks | The host never reads the file system ([below](#guest-disks-stay-unread-on-the-host)) |
| Fill its disks | Its own writes fail with `ENOSPC`. [Workspace full](../../faults/workspace-full.md) has the rest | The disks have fixed sizes, and a worker takes no new workloads with less than 10 GiB free |
| Lie in a report: the hydration, `workspaceStatus`, the nested repositories, the list of repositories in an archive, the changes since the start of a launch, the ignored files, the setup script | A misleading report about its own workload | The host doesn't base any decision outside the workload on them |
| Send a patch with anything in it | People and programs see what it sent | The host stops at its own limit while it reads. Whatever makes a commit applies the patch to its own copy of the repository, and review sees it |
| Send an archive of its output, or of the files of a workspace without a repository, with anything in it, such as a `.git` whose settings start a program, or a link that leads out | The host stores it. Somebody can unpack it on their own computer, which makes it riskier than a patch | The host stops at its own limit and [never unpacks it](#the-archive-on-the-host). afakt unpacks it for a person only by [fixed rules](#unpacking-for-a-person). Those protect the computer during the unpacking. Whoever then runs a file from it runs a stranger's code |
| Run `git init`, clone a repository, or plant an `.afakt/setup.sh` in a workspace without a repository | They're only files | [The kind in the server's record](#the-kind-comes-from-the-record) is still the same. The read route opens only for the other kind, and afakt doesn't run the script |
| Leave files that run later, such as a shell profile, harness settings, or Git hooks | They run in a later instance of the same workload, or in a one-off workload from its snapshot | A later one can have [more rights](../workloads/kept-files.md#added-rights), which then apply to these files too. afakt's own Git steps turn hooks and `core.fsmonitor` off |
| Lose its files on purpose, or refuse to save | The save isn't confirmed, so there's no new stored copy | The workload only harms itself |
| As a builder, export a crafted image | The kernel of each later guest of the repository mounts it | Those guests run the repository's own setup script anyway |

**A guest can't:**

- **Read another workspace.** Each workload gets only its own disks, and each disk only the one virtual machine that claimed it ([C3](../../security/controls/separate-disks.md)). A workload from a [snapshot](../workloads/snapshots.md) gets a copy on disks of its own.
- **Push to the forge without a credential for that.** In [the build workflow](../workloads/snapshots.md#the-build-workflow), the maker doesn't get one, unlike the one-off workload that runs after the hooks.
- **Keep the forge's token.** The token never enters the guest ([Network credentials](../workloads/network-credentials.md#git)).
- **Bring back an older copy of its disks.** The host supplies the disks, and the [checks before attaching a disk](suspend-and-resume.md#checks-before-attaching-a-disk) refuse an older version.

## Guest disks stay unread on the host

The host never mounts or reads the file system on a disk that a guest wrote. That's guarantee [G3](../../security/guarantees/guest-disks-not-mounted.md), for the [workload disks](../../security/assets/workload-disks.md) and the [copy of a repository](../../security/assets/repository-copy.md) on them.

- **A file system is a complex format,** and its code runs in the kernel. A crafted file system can attack whoever mounts or parses it. In a guest, that's the guest's own kernel, inside the boundary. On the host, it's a way out of the guest.
- **A program that parses ext4 is open to the same attack,** such as a library that reads files from a disk image without a mount. It runs with the rights of the worker.
- **The host only handles bytes.** It copies disks, cuts them into chunks, compresses, encrypts, and hashes them, and adds or removes the description for Hyper-V. Before the first boot of a new disk, the host can check that it has only zeros, or that it's an exact copy of a template. Nothing that the guest wrote is ever in it then.
- **Everything else comes through the guest agent.** That's the patch, the output, the archive of a workspace's files, the commands for files, and each report. The host reads the reports as messages with limits, and never as a file system. For a patch and an archive, it only counts the bytes and stores them.
- **Without a virtual machine, there are only the stored results.** The output archive and the patch or the archive of the files from the end of the last instance are there. Anything else takes a virtual machine.

The rule leads to these choices:

| Instead of | afakt |
| --- | --- |
| Formatting a disk on the host | Copies a formatted template |
| Reading the output from its disk on the host | Asks the guest before the `shutdown` |
| Checking a stored copy by mounting it | Checks digests, the version, the number of chunks, and the size |
| Mounting a workspace to repair it | Boots a virtual machine on it, which repairs the file system from its journal |

## Files of a workspace without a repository

A [workspace without a repository](contents.md#a-workspace-without-a-repository) gives its files back as an archive. These rules hold for it.

### The kind comes from the record

The server saves at creation whether a workspace has a repository. [Nothing that a guest says or writes changes that](../../../../../../requirements/server/repository-from-the-record.yaml), so an agent can't get more rights with a clone or a `git init`. From its creation to its deletion, such a workspace has these limits:

- The forge's read route never opens.
- Each `git.run` gets a clear error.
- afakt doesn't build a workspace image from it.
- afakt doesn't run a setup script that turned up in the files.

### The archive on the host

The guest makes the archive. The host stores the bytes and only counts them. It stops at its own limit, as with the output. It never unpacks the archive, not even to list the files. Where afakt shows a list, the guest sent it as a report, and it's as doubtful as each other report.

### No repository in the archive

**No `.git` is in the archive, at any depth.** Its settings can have a program that Git starts at the next `git status`, for example through `core.fsmonitor`. They can also hold a credential in the address of a remote. The working files of the repositories inside are in the archive, and the report lists each repository with its folder and commit.

**The name isn't enough** (proposed). Git also [takes a folder for a repository](../../../../../../constraints/git-repository-by-content.yaml) if it has `HEAD`, `objects`, and `refs`, or `HEAD` and `commondir`. In a trial with Git 2.53.0 and its default settings, `git status` ran the program from the `config` of a folder of the first kind. In one of the second kind, an alias from the settings ran. A folder on a Mac can even have these names in another case: one with `head`, `OBJECTS`, `Refs`, and `CONFIG` counted as a repository there, and its program ran. For that reason, the guest leaves these folders out too, and the rules for unpacking refuse them.

### Unpacking for a person

[When afakt unpacks an archive from a guest for a person](../../../../../../requirements/unpack-into-a-new-folder.yaml), these rules apply, wherever that happens. That covers the files of a workspace, the output, and what `afakt workload fs` copies to the computer. An honest guest already [leaves out what they forbid](contents.md#entries-that-stay-out) from each of these archives, and `afakt` prints the number of those entries. A hostile one doesn't, so only the check on the person's side counts.

- **Only into a new, empty folder.** afakt refuses each write that would leave it, also through a link. It also refuses an entry that would replace an earlier one, even if only the case of the names differs (proposed).
- **Only regular files, folders, and relative links that stay inside.** A hard link, a device, or an absolute path ends the unpacking, and so does an entry with a `..` in its name. The target of a relative link may have one, as long as the link stays inside. afakt finds that out by following the link in the finished tree. afakt's own repository has such a link in `LICENSES/`.
- **No name that's `.git` on a file system that ignores case.** That includes the other spellings that Git itself refuses for macOS and Windows, such as `git~1` (proposed).
- **No folder that Git takes for a repository by what's in it** (proposed). afakt compares `HEAD`, `objects`, `refs`, and `commondir` without case, on each kind of computer. A link with one of these names counts too. The check looks at the finished tree after the last entry, because a tar file can bring them in any order. It includes the new folder itself.
- **No owner from the archive, and no `setuid` or `setgid` bit.** Of the permissions, only the one to run a file stays (proposed).
- **Limits on the number of files and on the unpacked size,** counted while unpacking, and never taken from the archive's own numbers. 500,000 files and 4 GiB (proposed). That's 17 and 11 times what a clone of afakt has.
- **One bad entry ends it** (proposed). afakt stops, and deletes the new folder. The error has the entry's name, with control characters made visible. No honest guest sends such an entry, so afakt doesn't skip it and go on.

**These rules don't make the files safe to run.** A script, an editor's settings, or a build file in there is code from a stranger, as in [Take work out of a local workload](../../../../manual/guides/workloads/take-work-out.md). Another program, such as `tar`, doesn't have these rules at all, so nobody should unpack the archive with one.

**The web UI shows a file [only as text or as a download](../../../../../../requirements/server/web-files-as-text.yaml),** never as a page from afakt's own address. A script in such a page would have the web UI's access. The server doesn't unpack an archive for that. The web UI shows single files only from a workload that runs, and for the archive it shows the command of `afakt` that unpacks it (proposed).

### Comparing with the start of a launch

[The comparison](contents.md#launch-trees) happens in the guest. The Git that afakt uses there has its data outside `/workspace`. Hooks, `core.fsmonitor`, and all configuration from the workspace are off. The result is a report by the guest, so nothing outside the workload rests on it.

### Files from elsewhere

At first, a workspace without a repository [doesn't start from a folder or an archive](contents.md#other-sources). If it ever can, only the guest unpacks that source. The files of another workspace count as hostile there too.

## Which images a workspace may start from

Workspace images wait for the design of [prebuilt workspaces](volume.md#prebuilt-workspaces-later). A workspace image is a disk that a builder guest made, with the output of the repository's setup script. The guests of later workloads mount it.

- **For its own commit only.** An image from a branch other than the default branch serves only workspaces whose start commit is that image's commit. Such a workspace would run the same setup script anyway.
- **Across commits, only from the default branch** (proposed). Its code passed review, and the setup script of an unreviewed branch can leave anything in the image. Whether an older image may serve at all is [the open question](contents.md#open-question).
- **By recorded digest, never by tag.** A hydration takes only a digest that the server recorded at the end of a build, and the worker checks it while it gets the image. A worker can't sign an image. The record takes the place of a signature (proposed).
- **Changes to tracked files stop the build.** A setup script that hid such a change from the check would put it in each later patch, where review sees it.

## Reading from the forge

**The route never opens for a workspace without a repository.** That follows from the server's record, and a clone in the files doesn't change it. If the agent there clones a public repository, it does so as any program on the network, without afakt's token.

For a workspace with a repository, whether a hydration may fetch from the forge is [open](contents.md#open-question). If it may, it uses afakt's token through the route that [Network credentials](../workloads/network-credentials.md#git) describes. The workspace adds one rule to it: the guest's answer to `workspace.hydrate` comes after the fetch and before the setup script. The host closes the route when the answer arrives, so no code from the repository runs while it's open. A later instance never opens it.

## Stored copies

- **A registry can't read a stored copy.** It sees which chunks changed between two versions, and their sizes.
- **A registry can't swap, reorder, cut, or roll back a copy.** The [checks before attaching a disk](suspend-and-resume.md#checks-before-attaching-a-disk) find each of them.
- **Deleting a workload makes every copy of its disks unreadable,** because the server deletes their data keys. That only holds if no copy of the key got onto a disk. To reduce that risk, a worker that handles keys turns off core dumps. It refuses a host with unencrypted swap, unless its configuration accepts that.
- **A worker's host can read the disks while a workload runs.** The host is on the trusted side. The disks there have only the encryption of the host's own disk.

## What depends on the guest behaving

- That the report of the hydration is true, such as the commit and the status of the setup script.
- That `workspaceStatus`, the ignored files, and the nested repositories are true.
- That the output has what the agent wrote, and the patch what changed.
- That the archive of the files is complete, and has no `.git` in it. The rules for unpacking check the second again.
- That the report on the archive is true, such as the commit of each repository.
- That the comparison with the start of a launch is true.

A hostile guest can fake each of them. The worst result is a misleading report about its own workload. What protects a person's computer doesn't depend on the guest: that's the [unpacking](#unpacking-for-a-person).
