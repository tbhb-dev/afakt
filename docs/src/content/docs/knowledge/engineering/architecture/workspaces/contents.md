---
type: Architecture
title: Workspace contents
description: Where a workspace's files come from, how afakt builds and publishes workspace images, how a workload fills a workspace, and how changes come back out.
x-afakt-id: 01mayhcxkbervrq7d3m83tg8s1
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-5
  at: "2026-12-28T14:38:15Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code:2.1.358
      model: anthropic:claude-opus-5-5
      at: "2026-12-28T14:38:15Z"
tags: [afakt, workspaces, architecture]
sidebar: {label: Contents, order: 1}
x-afakt-relations:
  describes:
    - ../../../../../../requirements/command-line-tool/workload-commands/copy-repository-in.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/changed-files.yaml
    - ../../../../../../requirements/server/keep-workspace-images.yaml
    - ../../../../../../requirements/worker/no-image-after-tracked-change.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workspace contents

This page says what's on a workspace's disks, where it comes from, and how changes leave. [VM disks](../workloads/vm-disks.md) describes the disks themselves, and [Container filesystem](../workloads/container-filesystem.md) what a container sees of them.

## What's on the disks

The guest agent makes the folders on these two disks when it first mounts them. The root of each disk belongs to root, as [VM disks](../workloads/vm-disks.md#folders-on-the-disks) explains.

| Disk | Path in the guest | Folder | Owner | Use |
| --- | --- | --- | --- | --- |
| Workspace | `/work/.afakt/upper` | `upper/`, `work/` | Run user, root | Both folders of the overlay for `/workspace` |
| | | `output/` | Run user | `/output` in the container |
| | | `populated.json` | Root | The generation, the image, the commit, and the report of the first fill |
| | | `launch-trees/` | Root | The state of the files at the start of each launch, for comparing single launches |
| Home | `/work/home` | `home/` | Run user | The home folder |
| | | `seed.json` | Root | The image that the home folder started from |

- **The workspace is an overlay when there's a workspace image:** the image below, and the workspace disk on top. Without an image, `upper/` is the workspace itself. The disk only makes sense on the image that it started with, so a resume always uses that one.
- **`/output` is on the workspace disk,** so a suspend and a lost workload don't lose what an agent left there. What goes in, and when it's emptied, belongs to the design for agents.
- **The files on these disks are the guest's.** afakt reads them only through the guest agent, and a hostile guest can write anything there. [Trust](trust.md) has what follows from that.

## Sources

| Source | What `/workspace` has at the start | How |
| --- | --- | --- |
| Nothing | No files | Without `--repo` |
| A folder on the person's computer | The checked-out commit, without its history | `afakt workload create --local --repo PATH` |
| A repository on a forge | A checkout of the start commit, with the output of the repository's setup script | A [workspace image](#workspace-images) and a [fill](#filling) (planned) |

**An empty workspace is the base case.** A launch without a repository works from start to end, and none of its steps needs Git. The [patch](#the-patch) then compares with Git's empty tree, so it lists each file that the work made.

**The copy of a local repository** has the files of one commit, as a new commit without a parent. [Only the chosen commit](../../security/controls/only-the-checked-out-commit.md) describes what it leaves out.

A newer guest call, [`workspace.checkout`](../workloads/vm-control-api.md#workspacecheckout), can check such a copy out before the main command starts. It takes the bundle on a stream of its own, so the command's input and output keep only the command's bytes. Today no host sends it. Both `create --repo` and agent launches still give the bundle to a script in the guest, which runs beside the main process or becomes it, so this newer way has yet to replace either of them.

## Workspace images

A **workspace image** is one read-only ext4 file system with a checkout of the repository at one commit, and the files from its setup script, such as installed packages. Each workload can skip the clone and most of the setup.

**Contents of an image:**

- **The tree at its commit,** checked out, and owned by the run user.
- **Its `.git` folder,** a repository of its own, with the full history by default. It has the commit as `HEAD` and as `refs/heads/afakt/image`, and no other ref from the forge. It has no remote, its hooks folder is empty, and `.git/config` is as `git init` writes it.
- **What the setup script made in the tree,** such as `node_modules` or `.venv`.
- **Never a credential** or the address of a remote.

### The build

1. When afakt records a new commit on a branch of the repository, the server queues a build for that commit, once for each CPU architecture of its workers (proposed). A repeated or late notice of the same commit doesn't start a second build, because a build is for one commit and one architecture.
2. A [builder](../workloads/model.md), a workload without an agent and without a home disk, clones the repository through the [forge's read route](../workloads/network-credentials.md#git). That route closes before any code from the repository runs.
3. Next, the builder runs the repository's setup script, `.afakt/setup.sh`, if there is one.
4. With `workspace.export`, the guest prepares the image:
   1. First it removes the remote and the hooks, and resets `.git/config`.
   2. Then it writes the ref `refs/heads/afakt/image`, and checks that no file under Git's control has changed.
   3. From the tree, [`mke2fs -d`](https://man7.org/linux/man-pages/man8/mke2fs.8.html) makes an ext4 file system whose root belongs to the run user.
   4. Last, the guest compresses the file system in the `zstd` format and sends it.
5. While it receives the image, the worker hashes it and stops at the repository's limit for its size. Its own digest counts, never the guest's. It publishes the result as an OCI artifact with one file, `workspace.ext4.zst`, and the server records the digest.
6. Afterwards, the builder's virtual machine and its disks go.

- **The artifact records its sources,** which are the commit, toolchain, and setup script hash, along with the container image digest, CPU architecture, and disk size.
- **A build that fails publishes nothing,** and the last image stays the newest. A build that a launch waits for fails the launch too.
- **A setup script that changed a file under Git's control stops the build.** Otherwise each later patch would show that change as the agent's.
- **A fill only takes a digest that the server recorded.** [Trust](trust.md#which-images-a-workspace-may-start-from) says why.

### Picking an image

A new workspace for a repository takes the first that fits (proposed):

1. An image of the start commit.
2. A build of the start commit that's under way.
3. The newest image of the default branch, if [the open question](#open-question) allows it. The fill then fetches the start commit.
4. A build on demand.

- **An image from another branch serves only its own commit.** [Trust](trust.md#which-images-a-workspace-may-start-from) says why.
- **A new container image or a new toolchain needs a new workspace image** (proposed). A new VM image doesn't. All that it shares with the workspace image is ext4.

### Keeping images

- **It saves time if the worker already has the image.** In tests, the first package of a project passed its tests after 12.7 instead of 24.7 seconds on macOS, and after 12.5 instead of 22.9 seconds on Windows. On Linux, a worker that first had to get an image of 8 GiB was 4.8 seconds slower than without an image. For that reason, workers fetch new images before a launch needs them. That happens in the background, and the record of a launch says whether the image was there (proposed).
- **The worker keeps the newest 3 for each repository and architecture** (proposed). It also keeps each one that a workspace on this host started from, for as long as that workspace exists. That includes a suspended one.
- **The server's registry keeps an image for as long as any workspace needs it.** Another worker can then resume the workspace.

## The setup script

A repository can have an executable `.afakt/setup.sh` at its root. It's for what the agent needs in the tree and Git doesn't track, such as packages.

- **It runs at a build, and again at a fill from an older image,** if [the open question](#open-question) allows such a fill. It has to work when its own results are already there.
- **It may change only files that Git doesn't track.** The build checks that, and the report of a fill says whether it held.
- **It runs as the run user,** in `/workspace` (proposed). `AFAKT_SETUP_PHASE` is `build` in a builder, and `fill` otherwise (proposed).
- **It has no forge credential.** Its network follows the rules of the workload.
- **Its output goes to `/context/setup.log`** at a fill, and the last 4 KiB go into the report.

## Filling

The workspace picks the mode of `workspace.populate`. The [VM control API](../workloads/vm-control-api.md#workspace) has the call, its fields, and what the guest does in each mode.

| Mode | Used for |
| --- | --- |
| `fresh` | A new workspace from a repository, on an image |
| `empty` | A new workspace without a repository |
| `restart` | A `start` of an `exited` workload, on the same disks (proposed) |
| `resume` | A new workload on the disks of a suspended workspace |
| `build` | A builder that makes a workspace image |

The API also has the steps, the limits, and what happens after an error. These are the reasons behind them:

- **The answer comes before the setup script.** In modes that fetch something, if [the open question](#open-question) allows a fetch, the host lets the guest read the one repository with afakt's credential during the call. The setup script is code from the repository. By the time that it starts, that path no longer works.
- **After a failed fill, nobody knows what's on the new disks,** so afakt never uses them again.
- **A person or an agent can often repair a failed setup script,** so that alone doesn't fail the workload.

### First contents of the home folder

A workspace gets a new home disk when it starts, for each launch of an agent, and when [another agent](index.md#life-of-a-workspace) takes it over. Such a disk is empty. Mounting it would hide what the image has in that folder, such as a shell configuration or a version manager. To avoid that, the guest agent copies the image's home folder to each new disk:

1. First, it adds up the size. If it's more than half the disk, `container.create` fails with `home_seed_too_large`, and the message has both sizes.
2. The files go to `home.partial/` on the disk. The copy keeps permissions, numeric owners, links, and extended attributes. It doesn't follow symbolic links, and skips devices and sockets.
3. Once all data is on the disk, the guest agent renames the folder to `home/`. Next to it, it writes `seed.json`, with the digest of the image and the path.
4. afakt's own files for Git and the harness come after that, and replace the image's.

- **The image is the one of the default container.** Other containers that mount the home folder see the same files. If their image has other ones there, the mount hides them, and `afakt workload view` says so.
- **It happens once in the life of the disk.** If the disk has a `seed.json`, the guest agent skips the copy, even if the image is newer. After a crash halfway, only `home.partial/` exists. The next attempt deletes it and starts again.
- **The user can't change the marker.** The disk's own root belongs to root, and only `home/` is in the container.
- **If the files belong to another user,** the copy keeps that owner. `afakt workload view` shows a warning then.
- **A [builder](../workloads/model.md) gets the same first contents** in its home folder on scratch.

**Why a copy, and not an overlay?** An overlay would be faster to set up, but its writable layer only fits the exact image under it. A home disk has to work with the next image too.

The home folder of an image for development containers had 15 MB in one test. An image with a whole language in its home folder costs that much at the first start, and again when afakt first suspends the workspace. Nobody has measured how long the first copy takes.

## Changes that come out

Changes leave a workspace as patches and as files, and never as a push. The workspace's repository has no remote, and no host takes a push from a guest.

- **The patch** goes from the start commit to the current files, with `workspaceDiff`.
- **The archive of `/output`** has what an agent left for its caller, with `extractChanges`.
- **Commits as patches** come from `git.run` with `format-patch`, between a commit that the server recorded and the agent's head. [VM control API](../workloads/vm-control-api.md#files-and-repository-operations) has the rules.

### The patch

Agents may commit as often as they like. These commits are checkpoints, and never leave the guest as commits. The patch has committed and uncommitted changes alike.

`workspaceStatus` and `workspaceDiff` never use the agent's Git folder:

1. As root, the guest makes a temporary Git folder on scratch. It borrows the objects of the workspace, and has an index of its own.
2. It runs `git read-tree` with the start commit, and then `git add -A`. The workspace's ignore rules apply.
3. `git diff --cached` compares the two: with `--quiet` for `workspaceStatus`, and with `--binary` for `workspaceDiff`.
4. It deletes the temporary folder.

- **The agent's Git settings have no effect,** and nothing of the agent's runs.
- **Git repositories inside the workspace** aren't in the patch. `nested_repositories` lists them.
- **`from`** has to be a commit that the guest recorded when it filled the workspace, or a [launch tree](#launch-trees). For a tree, the temporary Git folder also borrows the objects in `launch-trees` on the workspace disk. The guest never looks up a name in the agent's refs. For an empty workspace, it's Git's empty tree.
- **The host sets the limit for a patch,** and enforces it as for every [tunnel](../workloads/vm-control-api.md#frames).

### Launch trees

`workload diff --from` can show the changes of one launch, when a workspace serves more than one (proposed). Before each launch but the first, the worker requests the state of the files with `record_tree`, in the call that writes `/input` and `/context`. The guest stores it as trees and files in `launch-trees` on the workspace disk, outside the overlay, so that a suspend keeps it.

- **The worker keeps the first tree of a launch,** so a repeated call can't change it.
- **It isn't a copy of the repository.** It has trees and files, but neither commits nor refs. The workspace's own repository is still the only one in the guest.
- **It's the guest's word.** Nothing that makes a commit uses it.

### At the end of a workload

`afakt workload diff` on an `exited` workload shows the patch that the supervisor stored at the [end of the workload](../workloads/lifecycle.md#exit), and on a suspended workspace too (proposed).

What becomes of the patch and the archive of `/output` belongs to the design for agents. Whatever makes a commit from it applies it to its own copy of the repository at the start commit, and checks it there. The host never applies it to the workspace's files.

## Open question

**May a fill start from an older image, and fetch the rest from the forge?** An image of the exact commit is often missing, because a build takes minutes. The fetch then needs afakt's token, through the [forge's read route](trust.md#reading-from-the-forge), which would be its second use besides the builder's clone. Recommendation: yes, from the newest image of the default branch only, and the fill runs the setup script again. Only without any image does afakt build one first.

- **With a yes,** a new commit starts after a fetch and the setup script, and the forge's token also serves a fill, only while afakt's own fetch runs.
- **With a no,** each new commit waits for a whole build, and the refs that a launch fetches beside its commit have to be in the image, which makes images for each launch and not for each commit.

## Later

- **Submodules and Git's Large File Storage.** A fill refuses a repository with either.
- **A cache image for each repository,** such as for Bazel, read-only beside the workspace image.
- **Other private repositories for the agent,** read-only, through the forge's read route.

## Tests that have to pass

- A build whose setup script changes a file that Git tracks publishes nothing.
- The patch of an empty workspace lists each file that the work made, and works without Git in the guest's image.
- A patch with checkpoint commits and with uncommitted changes has both, and leaves out a repository inside the workspace.
- First contents of the home folder: a copy that somebody interrupts, followed by a second try. A resume that doesn't copy. The warning for files of another user.
- A fill that fails doesn't leave a disk that a later workload uses.
