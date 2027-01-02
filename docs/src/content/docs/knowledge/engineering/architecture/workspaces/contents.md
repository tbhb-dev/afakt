---
type: Architecture
title: Workspace contents
description: Where a workspace's files come from, what a build needs, how changes come back out, and the workspace images that wait for prebuilt workspaces.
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
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2027-01-01T07:30:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2027-01-01T08:10:00Z"
tags: [afakt, workspaces, architecture]
sidebar: {label: Contents, order: 1}
x-afakt-relations:
  describes:
    - ../../../../../../requirements/command-line-tool/workload-commands/copy-repository-in.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/changed-files.yaml
    - ../../../../../../requirements/server/keep-workspace-images.yaml
    - ../../../../../../requirements/worker/no-image-after-tracked-change.yaml
    - ../../../../../../requirements/supervisor/patch-at-end.yaml
    - ../../../../../../requirements/supervisor/no-part-of-a-patch.yaml
    - ../../../../../../requirements/worker/patch-until-stored.yaml
    - ../../../../../../requirements/server/patch-after-the-workload.yaml
    - ../../../../../../requirements/server/repository-from-the-record.yaml
    - ../../../../../../requirements/server/no-git-without-repository.yaml
    - ../../../../../../requirements/supervisor/files-at-end.yaml
    - ../../../../../../requirements/supervisor/no-part-of-the-files.yaml
    - ../../../../../../requirements/workload/no-repository-in-archive.yaml
    - ../../../../../../requirements/workload/only-what-unpacks.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/copy-files-out.yaml
    - ../../../../../../constraints/git-nested-repository.yaml
    - ../../../../../../constraints/git-repository-by-content.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/copy-files-in.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workspace contents

[The workspace volume](volume.md) is a disk of its workload, and a repository is an optional source of its files. This page says what's on the disks, how changes leave, and what a build needs. [VM disks](../workloads/vm-disks.md) describes the disks themselves, and [Container filesystem](../workloads/container-filesystem.md) what a container sees of them.

## The first part

**The first part is what one real build of afakt's own repository needs** (proposed). Claiming the reservation gives the worker access to the recorded source commit. It starts the workload from the commit and the agents' image. The result includes a patch. Home disks and workspace images come later.

For it, read about [the toolchain of a build](#the-toolchain-of-a-build), its [disk and memory](#disk-and-memory-for-a-build), and [the patch](#the-patch). The rest is for later. That includes [a workspace without a repository](#a-workspace-without-a-repository). Agent builds use Git, so the first part only covers work that starts in a commit.

## What's on the disks

The guest agent makes the folders on these two disks when it first mounts them. The root of each disk belongs to root, as [VM disks](../workloads/vm-disks.md#folders-on-the-disks) explains.

| Disk | Path in the guest | Folder | Owner | Use |
| --- | --- | --- | --- | --- |
| Workspace | `/work/.afakt/upper` | `upper/`, `work/` | Run user, root | Both folders of the overlay for `/workspace` |
| | | `hydrated.json` | Root | The disk's version, and the report of the first hydration. With a repository, also the image and the commit |
| Home | `/work/home` | `home/` | Run user | The home folder |
| | | `seed.json` | Root | The image that the home folder started from |

- **The workspace is an overlay when there's a workspace image:** the image below, and the workspace disk on top. Without an image, `upper/` is the workspace itself. The disk only makes sense on the image that it started with, so each later instance uses that one.
- **The [output](../workloads/input-output.md) has a disk of its own,** outside the workspace.
- **The files on these disks are the guest's.** afakt reads them only through the guest agent, and a hostile guest can write anything there. [Trust](trust.md) has what follows from that.

## Sources

[The workspace volume](volume.md#sources) has the sources: an empty start, `git`, and `folder`. [The first instance](volume.md#the-first-instance-only) fills the workspace once. On `main`, `afakt workload create --local --repo PATH` copies the checked-out commit of a folder on the person's computer, with its history.

**A workspace doesn't need a repository.** A launch without one works from start to end, and none of its steps needs Git in the container's image. [Its files](#the-archive-of-the-files) come out as an archive.

**The copy of a local repository** has one commit under its own ID, with its history, and the guest checks it out with a detached `HEAD`. That's also what the design has for [a folder](volume.md#folder). [Only the chosen commit](../../security/controls/only-the-checked-out-commit.md) describes what it leaves out.

A newer guest call, [`workspace.checkout`](../workloads/vm-control-api.md#workspacecheckout), can check such a copy out before the main command starts. It takes the bundle on a stream of its own, so the command's input and output keep only the command's bytes. Today no host sends it, and the operations of [the workspace volume](volume.md) replace it and `workspaceDiff` in the guest's API. Both `create --repo` and agent launches still give the bundle to a script in the guest, which runs beside the main process or becomes it, so neither uses this newer way.

## A workspace without a repository

An agent can write a report or collect data, and that doesn't take a repository. **A workspace without a repository is a kind of its own,** and not a Git workspace that lacks something. At the start, it's empty. [Other sources](#other-sources) may come later.

It comes after [the first part](#the-first-part). That it's a kind of its own is certain, and so is that it [never gets a repository later](#the-kind-of-a-workspace). It also [starts empty](#other-sources) at first. The rules on [trust](trust.md#files-of-a-workspace-without-a-repository) hold for it too. All other details here are a proposal.

### The kind of a workspace

When the server creates a workload, it [saves whether the workspace has a repository](../../../../../../requirements/server/repository-from-the-record.yaml), from `git` or `folder` in the spec. **Nothing that a guest says or writes changes the record,** and afakt never looks for a `.git` to find out.

- **Without `git` or `folder`, there's no start commit,** so nobody has to interpret an empty one. With one of them, `status.workspace` [records the commit](volume.md#the-first-instance-only).
- **The kind has no name in a field of its own.**
- **Another source can join later** as a field of its own beside `git` and `folder`.
- **An agent may run `git init` or clone a repository.** The workspace is still one without a repository, and the clone is a folder with files. If the guest reports a commit all the same, the host drops it.
- **A person can't add a repository later.** They create a new workload with `git` or `folder`, and copy the files into it.

### Git in other parts

| Part | Without a repository |
| --- | --- |
| [Hydration](#hydration) | The first instance starts with an empty folder. It doesn't clone or check out anything, and no image or commit goes to the guest |
| [Workspace images](#workspace-images) | Nothing. afakt doesn't pick one, and never builds one from the files or from a clone in them |
| [The setup script](#the-setup-script) | Nothing. afakt doesn't run a script that turned up in the files, also when a clone has an `.afakt/setup.sh`. The agent can run it, like any other program |
| [Reading from the forge](trust.md#reading-from-the-forge) | Nothing to fetch for the workspace. The agent can clone public repositories over the [workload's own network](../workloads/network-egress.md). For a private one, the workload needs an entry of [`credentials`](../../../rfcs/0009-credential-brokering/rules.md#git-volumes) |
| [`git.run`](../workloads/vm-control-api.md#files-and-repository-operations) | [An error](../../../../../../requirements/server/no-git-without-repository.yaml), `no-repository`. It comes from the host, after a look at the record, and the guest doesn't see the call. Git in the container works as always |
| [The patch](#the-patch) from a start commit, and commits as patches | Nothing. The [archive of the files](#the-archive-of-the-files) takes their place, and afakt doesn't make a commit from it |

### Other sources

**At first, a workspace without a repository doesn't start from a folder or an archive.** The sources `git` and `folder` both have a repository. A person can [copy a folder into a workspace](../../../../../../requirements/command-line-tool/workload-commands/copy-files-in.yaml) that exists, and for most work that's enough. The spec can take such a source later. Then only the guest unpacks it, and never the host. The files of another workspace count as hostile, like anything else that a guest wrote.

## Workspace images

Workspace images, and their build, wait for the design of [prebuilt workspaces](volume.md#prebuilt-workspaces-later). They also wait for a trial to show that a cold build is too slow, and for builder workloads. The rest of this section has what's known about them.

A **workspace image** is one read-only ext4 file system with a checkout of the repository at one commit, and the files from its setup script, such as installed packages. Each workload can skip the clone and most of the setup.

**Contents of an image:**

- **The tree at its commit,** checked out, and owned by the run user.
- **Its `.git` folder,** a repository of its own, with the full history by default. It has the commit as `HEAD` and as `refs/heads/afakt/image`, and no other ref from the forge. It has no remote, its hooks folder is empty, and `.git/config` is as `git init` writes it.
- **What the setup script made in the tree,** such as `node_modules` or `.venv`.
- **Never a credential** or the address of a remote.

### The build

1. The server queues a build for each new commit that afakt records on a branch of the repository, once for each CPU architecture of its workers (proposed). It ignores late or repeated notices.
2. A [builder](../workloads/model.md) clones the repository. It's a workload without an agent and without a home disk. For a private repository, it has an entry of [`credentials`](../../../rfcs/0009-credential-brokering/rules.md#git-volumes), and its workload proxy adds the token. The entry allows its requests for as long as the instance has it.
3. Next, the builder runs the repository's setup script, `.afakt/setup.sh`, if there is one.
4. With `workspace.export`, the guest prepares the image:
   1. First it removes the remote and the hooks, and resets `.git/config`.
   2. Then it writes the ref `refs/heads/afakt/image`, and checks that no file under Git's control has changed.
   3. From the tree, [`mke2fs -d`](https://man7.org/linux/man-pages/man8/mke2fs.8.html) makes an ext4 file system whose root belongs to the run user.
   4. Last, the guest compresses the file system in the `zstd` format and sends it.
5. While it receives the image, the worker hashes it and stops at the repository's limit for its size. Its own digest counts, never the guest's. It publishes the result as an OCI artifact with one file, `workspace.ext4.zst`, and the server records the digest.
6. Then the builder goes, with its disks.

- **The artifact records its sources,** which are the commit, toolchain, and setup script hash, along with the container image digest, CPU architecture, and disk size.
- **A build that fails publishes nothing,** and the last image stays the newest. A build that a launch waits for fails the launch too.
- **A setup script that changed a file under Git's control stops the build.** Otherwise each later patch would show that change as the agent's.
- **A hydration only takes a digest that the server recorded.** [Trust](trust.md#which-images-a-workspace-may-start-from) says why.

### Picking an image

A new workspace for a repository takes the first that fits (proposed):

1. An image of the start commit.
2. A build of the start commit that's under way.
3. The newest image of the default branch. The guest then fetches what's missing, as for [prebuilt workspaces](volume.md#prebuilt-workspaces-later).
4. A build on demand.

- **An image from another branch serves only its own commit.** [Trust](trust.md#which-images-a-workspace-may-start-from) says why.
- **A new container image or a new toolchain needs a new workspace image** (proposed). A new VM image doesn't. All that it shares with the workspace image is ext4.

### Keeping images

- **It saves time if the worker already has the image.** In tests, the first package of a project passed its tests after 12.7 instead of 24.7 seconds on macOS, and after 12.5 instead of 22.9 seconds on Windows. On Linux, a worker that first had to get an image of 8 GiB was 4.8 seconds slower than without an image. For that reason, workers fetch new images before a launch needs them. That happens in the background, and the record of a launch says whether the image was there (proposed).
- **The worker keeps the newest 3 for each repository and architecture** (proposed). It also keeps each one that a workspace on this host started from, for as long as the workload of that workspace exists.
- **The server's registry keeps an image for as long as any workspace needs it.** Another worker can then run the next instance.

## The setup script

A repository can have an executable `.afakt/setup.sh` at its root. It's for what the agent needs in the tree and Git doesn't track, such as packages.

- **It only runs in a workspace with a repository.**
- **It runs at a build.** It has to work when its own results are already there. Whether it runs again at a start from an older image is part of the design of [prebuilt workspaces](volume.md#prebuilt-workspaces-later).
- **It may change only files that Git doesn't track.** The build checks that, and the report of a hydration says whether it held.
- **It runs as the run user,** in `/workspace` (proposed). `AFAKT_SETUP_PHASE` is `build` in a builder, and `hydrate` otherwise (proposed).
- **It doesn't get a real secret, but it can use every active entry** of the workload, also the one for a builder's clone. Its network follows the rules of the workload.
- **At a hydration, the report gets the last 4 KiB of its output.** But first, that needs the design of [prebuilt workspaces](volume.md#prebuilt-workspaces-later), so until then an init container of the spec has to do such work.

## The toolchain of a build

A build changes files and runs the repository's checks. For afakt, that takes `mise`, the tools that `mise.toml` pins, and what Bazel downloads and builds.

| Way | To build in afakt first | What each launch pays |
| --- | --- | --- |
| Today's agents' image, and `.afakt/setup.sh` | Nothing | The download of the tools, and a build from an empty Bazel cache |
| An ordinary image with the tools and a filled Bazel cache | Build rules that install the pinned tools and fill a cache, and a new image when a lock file changes | The build of what changed since the image |
| A home disk with a copy of the image's home folder | A home disk, which `main` doesn't have, its [first contents](#first-contents-of-the-home-folder), and the image of the row above | The same as with that image. It only has what's in the home folder |
| A workspace image with a setup script | A builder, the export, the registry record, the hydration, and the overlay | The same as today, for afakt: the image keeps what the script made in the tree, and `mise` and Bazel write into the home folder |

**The first part takes today's agents' image** (proposed), because nobody has to build anything for it. The image has `mise` and Git. The launch has the repository's copy, and the prompt tells the agent to run `.afakt/setup.sh` first. That script installs `bazel` and the tools of the commit hooks, and sets `origin/main`, which `af pr check` compares with. The installed tools aren't on `PATH`. For that reason, the prompt also says to run them with `mise exec --`.

- **The agent runs the script, and not afakt.** A setup script is code from the repository, which the agent can run anyway.
- **Downloads go over the public connections** that each local workload [has](../workloads/network-egress.md).
- **There's no remote cache.** A workload has no token for one, and this design doesn't give it one.
- **A caller sets `timeLimit` to `2h`,** the longest one, because the setup counts against it.

**What a cold build costs.** One trial of a local workload on an arm64 Mac, with 4 virtual CPUs and 6 GiB of memory, built `//cmd/afakt` in 137 seconds, then ran the tests of `//internal/domain/...` in 104 seconds. Afterwards, 4.4 GiB of the scratch disk were in use ([tbhb-dev/afakt#1787](https://github.com/tbhb-dev/afakt/pull/1787)). It used a Debian build image. It didn't run the setup script or the whole check.

**`UNPROVEN`: the time, disk, and memory of `af pr check` on a small change in the agents' image,** after the setup script, and whether the image lacks a program that the build needs. One trial on a Mac can measure them, with today's `main`:

1. From a checkout of afakt, create a local workload from the agents' image with `--repo .`.
2. In it, time `.afakt/setup.sh`.
3. Change one line of Go code, commit it, and time `mise exec -- bazelisk run //cmd/af-next -- pr check`.
4. Read the disks from `afakt workload view`. For memory, watch for a program that the guest's kernel ends.

If the setup and the first check take more than 15 minutes (proposed), the next step is an image with the tools and a filled cache. The [published workspace image](#workspace-images) stays the destination, and [Workspace images](#workspace-images) says what it waits for.

## Disk and memory for a build

| | A local workload on `main` | A build of afakt |
| --- | --- | --- |
| Virtual CPUs | 4 | The same |
| Memory | 6 GiB, of which the guest keeps 384 MiB from the container | The trial above built and tested a part with it. The whole check is `UNPROVEN` |
| `/workspace` disk | 32 GiB | A copy of the repository with its history and checkout took 521 MiB in a local workload on a Linux host |
| Scratch disk, with the home folder and `/tmp` | 64 GiB | 4.4 GiB in the trial above. The whole check is `UNPROVEN` |
| Free space on the host at the start | 10 GiB | The same. The disks are sparse, and the host needs room for what the build writes |

**The first part changes none of these** (proposed). If the trial runs out of memory, the task's `resources` ask for more, which comes with [step 4](../agents/spec/steps.md#steps) of the agent design. A full scratch disk breaks a workload, as [Storage in a local workload](../../../../manual/explanation/workloads/storage.md) explains, so the trial watches that disk too.

## Hydration

[Hydration](../../../terms/hydration.md) puts the files into a workspace. [The first instance only](volume.md#the-first-instance-only) says when the guest fills one, and what happens after an error.

**A person or an agent can often repair a failed setup script,** so that alone doesn't fail the workload.

## First contents of the home folder

A workload's home folder is on a disk of its own, which each later instance gets back. A new home disk is empty. Mounting it would hide what the image has in that folder, such as a shell configuration or a version manager. To avoid that, the guest agent copies the image's home folder to each new disk:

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

The home folder of an image for development containers had 15 MB in one test. An image with a whole language in its home folder costs that much at the first start, and again when afakt first stores the disks. Nobody has measured how long the first copy takes.

## Changes that come out

Changes leave a workspace as patches and as files. [The build workflow](../workloads/snapshots.md#the-build-workflow) says how a commit gets to the forge, and it isn't from the agent's own workload.

- **The patch** goes from the start commit to the current files, with `workspaceDiff`. Only a workspace with a repository has one. It [covers the workspace's own disk](volume.md#the-patch).
- **The [archive of the files](#the-archive-of-the-files)** takes its place without a repository, with `workspace.archive` (proposed).
- **The archive of the [output](../workloads/input-output.md)** has what an agent left for its caller, with `extractChanges`. It [leaves out the same entries](#entries-that-stay-out) as the archive of the files.
- **Commits as patches** come from `git.run` with `format-patch`, in a workspace with a repository, between a commit that the server recorded and the agent's head. [VM control API](../workloads/vm-control-api.md#files-and-repository-operations) has the rules.

### The patch

Agents may commit as often as they like. These commits are checkpoints, and the patch doesn't keep them as commits. The patch has committed and uncommitted changes alike.

**The patch goes from the start commit to the files on disk.** A file counts as committed if the commit that the workspace's `HEAD` names at the end has it (proposed). By that:

- **Each committed file is in the patch as it's on disk,** with its uncommitted edits, and an uncommitted deletion is a deletion there too. This includes a file that the agent added by force although an ignore rule matches it.
- **An uncommitted file is in it unless an ignore rule matches it.** Only the rules of the workspace's `.gitignore` files count, and not those of `.git/info/exclude`.
- **It also has each committed removal.** A copy that's still on disk counts as an uncommitted file. If a rule matches the copy, the patch deletes the file. Without a rule, the patch has the copy.

This also holds after `HEAD` moved to a commit that has nothing to do with the start commit. The patch then deletes a file of the start commit that this commit doesn't have and a rule matches, also if the agent never touched it.

`workspaceStatus` and `workspaceDiff` never run Git with the agent's Git folder:

1. As root, the guest makes a temporary Git folder on scratch. It borrows the objects of the workspace, and has an index of its own.
2. It runs `git read-tree` with the commit that the workspace's `HEAD` names (proposed). The guest reads that name from the ref files as data, without following a link. The index then has each committed file, and no file that a commit removed.
3. It takes each repository entry out of that index (proposed). For such an entry, `git add` would run `git status` in the folder, with that folder's settings. Those settings can specify a program.
4. It runs `git add -A`, and leaves out each folder with a repository that the start commit doesn't have. Git would stop at one without a commit. An ignore rule only applies to a file that isn't in the index. A file that's gone from the disk, or is behind a link now, leaves the index.
5. From that index, it takes out each nested repository that the start commit doesn't have. It puts back each submodule that the start commit and `HEAD` both have, if its folder is on the disk and step 4 found nothing in it, as in an empty one. The entry is the one of `HEAD` (proposed).
6. `git diff --cached --ignore-submodules=none FROM` compares that index with `from`: with `--quiet` for `workspaceStatus`, and with `--binary` for `workspaceDiff`. Without a commit in the command, Git looks for a `HEAD`. The temporary folder has none, and Git would then compare with the empty tree and show each file as added.
7. It deletes the temporary folder.

- **The agent's Git settings have no effect,** and nothing of the agent's runs.
- **Git repositories inside the workspace** aren't in the patch. `nested_repositories` lists them. Without steps 4 and 5, Git would [put each one in as a commit ID](../../../../../../constraints/git-nested-repository.yaml). A folder with files that the agent committed to the workspace's repository isn't one of them, also if it became a repository later.
- **If the guest can't read the commit that `HEAD` names,** there's no whole patch (proposed), because nothing else says which files the agent committed.
- **`from`** has to be a commit that the guest recorded when it hydrated the workspace. The guest never takes `from` from a name in the agent's refs. `workspaceStatus` doesn't have the parameter, and takes the start commit. Without a repository, only Git's empty tree works, for a workspace that started empty.
- **The host sets the limit for a patch,** and enforces it as for every [tunnel](../workloads/vm-control-api.md#frames).
- **A link in the way to an object is an error.** That's `.git`, `.git/objects`, a folder in it, or a file in one of those, which Git would all follow as root. A `.gitignore` or `.gitattributes` that's a link has no effect, because Git refuses to read it.

### The patch in the first part

In a build, one patch from the start commit to the final files in `/workspace` shows the change (proposed). [The build workflow](../workloads/snapshots.md#the-build-workflow) says how the commit gets to the forge.

| Question | Choice | Why |
| --- | --- | --- |
| Who makes it | The guest agent, with `workspaceDiff`, when the supervisor asks | The guest has its own Git. It doesn't run a program or a setting of the image, and the host doesn't read a disk |
| When | At the end of each instance that started from a commit, after the last main container and before `shutdown`. Also after a `stop` and after the deadline | The agent's programs have ended by then, and a person can still use work from a failed run |
| How large | 8 MiB and at most 1 minute. After a `stop`, there's only [what's left of the stop](../workloads/lifecycle.md#exit). A larger or later patch doesn't count, not even in part | The limit is far above a change that a person reviews. A part of a patch can still apply |
| Where it goes | The supervisor writes it to the workload's folder, unread. The worker sends it to the server's content store before it reports the end, and keeps it until the server confirms | It's an output, and [content stays out of workflows](../workloads/launchers.md#content-stays-out-of-workflows) |
| How a caller reads it | The result has its size and SHA-256 digest, and the [route](../agents/tasks-and-conversations.md#routes) `/launches/{launch}/patch` returns it. Until there are task routes, that's `/api/v1/agent-launches/{id}/patch` | Its callers are those of the result. With a route of its own, the patch doesn't make a read of the result larger |
| How long the server keeps it | As long as the launch's output | One rule for both |

**There's no hydration call yet.** Until there is one, neither `workspaceDiff` nor [`workspace.archive`](#the-archive-of-the-files) waits for `workspace.hydrated`, and the supervisor calls one of the two on today's mounted workspace as soon as the last main container has exited. A workload that starts in a commit gets `workspaceDiff`, and one without it `workspace.archive`. [The order of the calls](../workloads/vm-control-api.md#order) has the same exception.

**The supervisor makes the call at the end of an instance,** through the workload proxy. A whole patch becomes the file `patch` in the instance's folder. The record `patch-result` beside it has the size and digest. Without a whole patch, the record has `PatchTooLarge` or `PatchMissing`. Sending the patch to the server is a later part of the build. [The VM control API](../workloads/vm-control-api.md#workspacediff) says what the call does so far.

**`from` is the commit that the workspace started with.** The answer to the hydration has its ID, and the supervisor keeps it until the end. That's the caller's own commit, under the same ID. The patch applies to it.

| The launch | Outcome | Patch |
| --- | --- | --- |
| The harness succeeds | `Succeeded` | Yes. It's empty if nothing changed |
| The harness fails | `Failed`, with the harness's reason | Yes |
| Somebody stops it | `Cancelled` | Yes, if it arrives before the stop is over |
| It reaches its time limit | `TimedOut` | Yes |
| The harness succeeds, and the patch is over the limit | `Failed` with `PatchTooLarge` | No |
| The harness succeeds, and no whole patch arrives | `Failed` with `PatchMissing` | No |
| Nobody can tell how the harness ended | `Lost` | No |

A review that starts from a commit gets a patch too, and can fail for these two reasons as well.

**Without a whole patch, a `delete` of the workload loses the work,** because the first part doesn't keep disks. If the harness didn't succeed, the launch keeps the harness's reason, and the result doesn't have a `patch`.

**The code on `main` fills the index from the start commit** in step 2, which leaves out a committed file that a rule matches, and a committed removal with an ignored copy. It also puts back a submodule with the start commit's entry.

**An earlier trial, with the index from the start commit,** used a one-commit copy of afakt's repository, made by `repository.sh`, on a Linux host, outside a workload. It changed the copy with a checkpoint commit, uncommitted edits, a deletion, a binary file, a program, and a nested repository. After 1.5 seconds, there was a patch of 4.7 KB. In a new clone, `git apply` on the source commit then gave the same tree as the temporary index.

**A trial of these steps** ran with Git 2.53.0 on a Linux host, outside a workload, in small repositories. It found the commit with `git rev-parse`, and not from the ref files, and named the workspace's objects in `alternates`. `git apply --index` put each patch into a clean checkout of the start commit:

| Path | At the start | What the agent did | With the patch |
| --- | --- | --- | --- |
| `settings.json` | Tracked | `git rm --cached` in a commit. The copy stayed, and a rule matches it | Deleted |
| `settings.json`, in another repository | Tracked | The same, without a rule | The copy |
| `forced.log` | Not tracked | Committed by force against a rule | There |
| `forced2.log` | Not tracked | The same, and then an edit | There, with the edit |
| `edit.txt` | Tracked | An edit, not committed | With the edit |
| `gone.txt` | Tracked | `rm`, not committed | Deleted |
| `new.txt` | Not tracked | A new file, not committed | There |
| `secret.env` | Not tracked | A new file that a rule matches | Not there |
| `staged.log` | Not tracked | `git add -f`, and no commit | Not there |
| `excluded.txt` | Not tracked | A new file that only `.git/info/exclude` names | There |
| `vendor/new`, `vendor/empty` | Not tracked | One new repository with a commit, and one without | Not there |
| `vendor/committed` | Not tracked | A repository, committed as a commit ID. Its settings specify a filter | Not there |
| `swap/x.txt` | Tracked | Its folder became a repository, committed as a commit ID | Deleted |
| `lib/a.txt` | Tracked | An edit, and a new repository in `lib` | With the edit |
| `sub` | Tracked, a submodule | Nothing. Its folder is empty | Kept |
| `sub`, in another repository | Tracked, a submodule | A commit of a new commit ID. Its folder is empty | The patch has the new ID |
| `subgone`, `subgoneign` | Tracked, submodules | `git rm --cached` in a commit. Both folders are empty, and a rule matches one | Deleted |
| `linked/data.txt` | Tracked | `linked` became a link to a folder outside. One repository committed that, and another didn't | Deleted, and `linked` is the link |
| `deep/f.log` | Not tracked | Committed against a rule, and then `deep` became such a link | Not there |
| `a.txt` | Tracked | `HEAD` moved to an unrelated commit, which has an edit of it | With the edit |
| `b.txt` | Tracked | That commit doesn't have it, and no rule matches it | Kept |
| `c.txt`, `d.log` | Not tracked | That commit has them, `d.log` against a rule | There |
| `kept.log` | Tracked, and a rule matches it | Left on disk, and that commit doesn't have it | Deleted |

No patch had anything from the folder outside, and no program of the repositories ran. With the index from the start commit, the patch kept `settings.json` of the first row and `kept.log`, and didn't have the new submodule ID. With the index from `HEAD` and without steps 3 to 5, Git ran the filter of `vendor/committed`, and didn't make a patch while `vendor/empty` was there. The trial didn't run the guest's code.

**Set aside:**

- **The diff in the answer.** The model types it again, and can get it wrong.
- **A script around the harness prints the patch.** It mixes with the harness's output, and a `stop` ends the script too.
- **The patch in the result of today's route,** through Temporal. It would let builds run before the [split](../workloads/scheduling.md#the-split), with code that the split deletes.

### The archive of the files

**A workspace without a repository gives back an archive of its files, and no patch** (proposed). A patch would have nothing to compare with. It would also [leave out each repository inside](../../../../../../constraints/git-nested-repository.yaml), so an agent that clones one and works in it would lose that work.

It's decided that ignored files stay out of it, that the server's content store grows for it, and that a launch may fail without a whole one.

| Question | Choice | Why |
| --- | --- | --- |
| Who makes it | The guest agent, with `workspace.archive`, when the supervisor asks | The same reasons as for the patch. It lists the files itself, and doesn't run a program of the image or of a repository inside |
| When | At the end of each instance in a workspace without a repository, at the same moment as a patch | [The supervisor keeps it](../../../../../../requirements/supervisor/files-at-end.yaml) also after a failure, a `stop`, or the deadline |
| How large | 256 MiB as a tar file with `zstd`, and at most 1 minute. After a `stop`, there's only [what's left of the stop](../workloads/lifecycle.md#exit). A larger or later one doesn't count, [not even in part](../../../../../../requirements/supervisor/no-part-of-the-files.yaml) | The files of one clone of afakt take 53 MiB, so there's room for more than four |
| Where it goes | The same way as the patch: to the workload's folder, and then to the server's content store | The host counts its bytes, and [never unpacks it](trust.md#the-archive-on-the-host), not even to list its files |
| How a caller reads it | The result has its size, its SHA-256 digest, and the guest's report. The [route](../agents/tasks-and-conversations.md#routes) `/launches/{launch}/workspace-files` returns the archive, and a command of `afakt` unpacks it by [fixed rules](trust.md#unpacking-for-a-person) | A person shouldn't have to unpack it with a program that lacks these rules |
| How long the server keeps it | As long as the launch's output | One rule for all |

**What's in it:**

- **Regular files, folders, and relative links that stay inside.** The target of a link may have a `..`, as long as it doesn't lead out. A file with more than one hard link is in it once for each name.
- **The files of the repositories inside,** as on the disk, with uncommitted changes.

**What isn't:**

- **No file that a `.gitignore` in the workspace excludes.** Otherwise, the output of one build could push the work over the limit. The report counts them. The patch and the list of changed files leave such files out too, unless the agent [committed](#the-patch) them.
- **Nothing that afakt [refuses to unpack for a person](trust.md#unpacking-for-a-person),** as the next section says.

#### Entries that stay out

[One forbidden entry ends the unpacking](trust.md#unpacking-for-a-person) of a whole archive, so a copy of a folder with a clone in it would always fail. [The guest prevents that](../../../../../../requirements/workload/only-what-unpacks.yaml). It leaves out such entries from each archive that it makes, whether for `workspace.archive`, for `extractChanges`, or for `fs.read` with `archive` or with more than one path. `left_out` in the answer has their number.

- **[No `.git`](../../../../../../requirements/workload/no-repository-in-archive.yaml), at any depth,** in upper or lower case, and no matter whether it's a folder, a file, or a link. That includes the other spellings that Git refuses, such as `git~1`. A `.git` from a hostile guest can run a program as soon as somebody calls `git status` next to it. An honest one can have a credential in the address of a remote.
- **No folder that Git [takes for a repository without that name](../../../../../../constraints/git-repository-by-content.yaml),** such as a bare clone. The guest compares the names in a folder without case, and checks the top folder too. If that's a repository itself, the archive is empty (proposed).
- **No absolute link, link that leads out, device, socket, or pipe.** A Python environment has such links, for example.
- **Only one of two names that differ in nothing but their case** (proposed). Most Macs and Windows computers can't keep both in a folder.

The output and the files that a person copies keep what a `.gitignore` excludes, because somebody asked for that folder.

#### Report and limits of the archive

**The report** comes with the answer. It's the guest's word:

| Field | Meaning |
| --- | --- |
| `repositories` | Up to 256 repositories inside. Each has its `path`, its `commit` if there is one, and `unpushed`, the number of commits that no branch of a remote in that clone has. The address of a remote isn't there, because it can hold a credential |
| `ignored_files`, `left_out` | The number of files that a `.gitignore` excluded, and of entries that [each archive leaves out](#entries-that-stay-out). A folder counts once, with everything in it |

**The archive loses commits that nobody pushed,** and other branches and stashes. It has the files of the last state, and `unpushed` shows that there was more. To hand over commits, an agent can write patches to `/mnt/workload/output`. [Later](#later), the guest makes a bundle for each repository.

**A launch without a whole archive** ends like one without a whole patch. If the harness succeeded, the launch is `Failed` with `WorkspaceFilesTooLarge` or `WorkspaceFilesMissing`, and the answer is still in the result.

**The content store has to grow for this.** Today it holds [512 MiB in all](../08-crosscutting-concepts.md#sources-of-truth), so two full archives, and then it refuses everything else too. The step that sends the archive also raises that limit, and deletes an archive with its launch.

`UNPROVEN`: how long a guest takes to pack and send 256 MiB. The size of 53 MiB is the tree of afakt's repository at one commit, with 28,703 files and 357 MiB unpacked, after `zstd` at level 3 on a Linux host.

### At the end of a workload

`afakt workload diff` on a `Finished` workload shows the patch that the supervisor stored at the [end of the instance](../workloads/lifecycle.md#exit) (proposed). A conversation also gets a patch [before each suspension](../workloads/instances.md#idle-conversations). Without a repository, there's no patch. The output then refers to the command that unpacks [the archive of the files](#the-archive-of-the-files). For a workspace without a repository, nobody has designed a comparison yet that [lists the changed files](../../../../../../requirements/command-line-tool/workload-commands/changed-files.yaml). That comes in a step of its own, after the first build through the server.

What becomes of the patch, the archive of the files, and the archive of the output belongs to the design for agents. Whatever applies a patch does that on its own copy of the repository at the start commit, and checks it there. The host never applies it to the workspace's files.

## Later

- **Submodules and Git's Large File Storage.** A hydration refuses a repository with either.
- **A cache image for each repository,** such as for Bazel, read-only beside the workspace image.
- **Other repositories for the agent,** as `git` volumes, which [come with the RFC on volumes](volume.md#other-volumes-inside-it).
- **A Git bundle for each repository inside,** made in the guest, for commits that nobody pushed. A bundle only has objects and refs, so it has no hooks and no settings.

## Tests that have to pass

- A build whose setup script changes a file that Git tracks publishes nothing.
- The archive of a workspace without a repository has each file that the work made, and works without Git in the container's image. It has the changed files of two clones, and a search for `.git` finds nothing. The report has both clones with their commits.
- A copy of `/workspace` from a workspace with a repository arrives on a person's computer, and so does an `/mnt/workload/output` with a clone and a Python environment in it. Neither has a `.git` or an absolute link, and the command prints the number of entries that it left out.
- Without a hydration call, a workload with a repository ends with a patch, and one without it with an archive.
- After `git init` and a clone in such a workspace, `git.run` still answers `no-repository`, and without an entry of `credentials` no request gets a token. A planted `.afakt/setup.sh` doesn't run at the next instance.
- A patch with checkpoint commits and with uncommitted changes has both, and each committed file that an ignore rule matches. It deletes a file that a commit removed, also when an ignored copy stays. It leaves out a repository inside the workspace, and doesn't run a filter of one that the agent committed.
- First contents of the home folder: a copy that somebody interrupts, followed by a second try. A later instance that doesn't copy. The warning for files of another user.
- A hydration that stops in the middle doesn't leave files that a later instance uses.

## Draft faults and alarm

These are rows until the code exists. The step of the build that adds the code adds the page.

**Faults of hydration and workspace images,** which only concern a workspace with a repository:

| Fault | Leads to | Handled by | Response | Severity | Probability | Criticality |
| --- | --- | --- | --- | --- | --- | --- |
| A hydration fails or runs out of time | Can't start | Supervisor | Fail. It destroys the virtual machine, and the instance is `Failed` with [the reason](volume.md#the-first-instance-only) | 2 | 2 | 4 |
| The setup script fails during a hydration | Work blocked | Workload | None. The report says so, and the launch goes on | 1 | 3 | 3 |
| The build of a workspace image fails | Can't start | Server | Fail. It publishes nothing, the last image stays, and a build on demand fails its launch | 2 | 3 | 6 |

**Faults of the first part,** as rows in the same way. The rows on the patch only concern a workload that starts in a commit:

| Fault | Leads to | Handled by | Response | Severity | Probability | Criticality |
| --- | --- | --- | --- | --- | --- | --- |
| The guest stops or hangs while it makes or sends the patch | Work lost | Supervisor | Fail. It drops what arrived, and the launch has `PatchMissing` | 3 | 2 | 6 |
| The patch is over 8 MiB | Work lost | Supervisor | Fail with `PatchTooLarge` | 3 | 1 | 3 |
| Git can't make the patch, because the agent removed the objects of the start commit, or filled the scratch disk | Work lost | Supervisor | Fail with `PatchMissing` | 3 | 1 | 3 |
| The server can't store the patch, because it's down or its content store is full | Work blocked | Worker | Retry. The worker keeps the patch | 2 | 2 | 4 |
| The setup and the build don't fit into the launch's time limit | Work blocked | Supervisor | Fail. The launch is `TimedOut`, with its patch | 2 | 3 | 6 |
| A build uses up the guest's memory | Work blocked | Workload | None. The guest's kernel ends a program of the container, and the agent sees that | 2 | 2 | 4 |

**Faults of a workspace without a repository,** also as rows:

| Fault | Leads to | Handled by | Response | Severity | Probability | Criticality |
| --- | --- | --- | --- | --- | --- | --- |
| The guest stops or hangs while it makes or sends the archive of the files | Work lost | Supervisor | Fail. It drops what arrived, and the launch has `WorkspaceFilesMissing` | 3 | 2 | 6 |
| The archive of the files is over 256 MiB | Work lost | Supervisor | Fail with `WorkspaceFilesTooLarge` | 3 | 2 | 6 |
| The server can't store the archive, because it's down or its content store is full | Work blocked | Worker | Retry. The worker keeps the archive | 2 | 3 | 6 |
| The archive lacks an agent's commits in a repository inside, because nobody pushed them | Work lost | Workload | None. The files are in the archive, and the report has the number of such commits | 2 | 3 | 6 |
| An archive has an entry that the rules for unpacking forbid | Work blocked | Agent commands | Stop. The command deletes the new folder and names the entry. The archive stays on the server | 2 | 1 | 2 |

For a download that fails during the setup, see [Destination unreachable](../../faults/destination-unreachable.md).

**Alarms,** with the fields of [alarm definitions](../alarms/definitions.md), as a proposal:

| Alarm | `level` | `faults` | `after` | `agent-time` | `agent-tries` | `actions` | `ends-when` | `procedure` |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| A patch, or later an archive of the files, waits for the server (first part) | `today` | The server can't store the patch or the archive | `1h` | `4h` | 3 | Check the server's content store, and restart the server | None has waited for more than 1 hour | `patch-stuck` |
