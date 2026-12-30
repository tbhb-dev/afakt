---
type: Architecture
title: Workspace contents
description: Where a workspace's files come from, how afakt builds and publishes workspace images, how a workload hydrates a workspace, and how changes come back out.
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
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workspace contents

A workspace is files, and a repository is an optional source of them. This page says what's on a workspace's disks, where it comes from, and how changes leave. [VM disks](../workloads/vm-disks.md) describes the disks themselves, and [Container filesystem](../workloads/container-filesystem.md) what a container sees of them.

For [the first part](index.md#the-first-part), read about [the toolchain of a build](#the-toolchain-of-a-build), its [disk and memory](#disk-and-memory-for-a-build), and [the patch](#the-patch). The rest is for later. That includes [a workspace without a repository](#a-workspace-without-a-repository).

## What's on the disks

The guest agent makes the folders on these two disks when it first mounts them. The root of each disk belongs to root, as [VM disks](../workloads/vm-disks.md#folders-on-the-disks) explains.

| Disk | Path in the guest | Folder | Owner | Use |
| --- | --- | --- | --- | --- |
| Workspace | `/work/.afakt/upper` | `upper/`, `work/` | Run user, root | Both folders of the overlay for `/workspace` |
| | | `output/` | Run user | `/output` in the container |
| | | `hydrated.json` | Root | The generation, and the report of the first hydration. With a repository, also the image and the commit |
| | | `launch-trees/` | Root | The state of the files at the start of each launch, for comparing single launches |
| Home | `/work/home` | `home/` | Run user | The home folder |
| | | `seed.json` | Root | The image that the home folder started from |

- **The workspace is an overlay when there's a workspace image:** the image below, and the workspace disk on top. Without an image, `upper/` is the workspace itself. The disk only makes sense on the image that it started with, so a resume always uses that one.
- **`/output` is on the workspace disk,** so a suspend and a lost workload don't lose what an agent left there. What goes in, and when it's emptied, belongs to the design for agents.
- **The files on these disks are the guest's.** afakt reads them only through the guest agent, and a hostile guest can write anything there. [Trust](trust.md) has what follows from that.

## Sources

| Source | What `/workspace` has at the start | How |
| --- | --- | --- |
| Nothing | No files, in a workspace without a repository | Without `--repo` |
| A folder on the person's computer | The checked-out commit, with its history | `afakt workload create --local --repo PATH` |
| A repository on a forge | A checkout of the start commit, with the output of the repository's setup script | A [workspace image](#workspace-images) and a [hydration](#hydration) (planned) |

**A workspace doesn't need a repository.** A launch without one works from start to end, and none of its steps needs Git in the container's image. [Its files](#the-archive-of-the-files) come out as an archive.

**The copy of a local repository** has one commit under its own ID, with its history, and the guest checks it out with a detached `HEAD`. [Only the chosen commit](../../security/controls/only-the-checked-out-commit.md) describes what it leaves out.

A newer guest call, [`workspace.checkout`](../workloads/vm-control-api.md#workspacecheckout), can check such a copy out before the main command starts. It takes the bundle on a stream of its own, so the command's input and output keep only the command's bytes. Today no host sends it. Both `create --repo` and agent launches still give the bundle to a script in the guest, which runs beside the main process or becomes it, so this newer way has yet to replace either of them.

## A workspace without a repository

An agent can write a report or collect data, and that doesn't take a repository. **A workspace without a repository is a kind of its own,** and not a Git workspace that lacks something. It has the same disks, sizes, states, and suspends as any other. It starts empty. [Other sources](#other-sources) may come later.

Its pull requests come [after the first part](index.md#after-the-first-part). That it's a kind of its own is certain, and so is that it [never gets a repository later](#the-kind-of-a-workspace). It also [starts empty](#other-sources) at first. The rules on [trust](trust.md#files-of-a-workspace-without-a-repository) hold for it too. All other details here are a proposal.

### The kind of a workspace

When the server creates a workspace, it [saves whether that has a repository](../../../../../../requirements/server/repository-from-the-record.yaml). **Nothing that a guest says or writes changes the record,** and afakt never looks for a `.git` to find out.

- **The record has an optional field `repository`.** The name, the ref, the start commit, the fetched refs, and the digest of the workspace image are all inside it. Without the field, the record has none of them, so nobody has to interpret an empty commit.
- **The kind has no name in a mode or a field.** The mode `empty` says how the disks start, and not which kind the workspace is.
- **Another source can join later** as a field of its own beside `repository`.
- **An agent may run `git init` or clone a repository.** The workspace is still one without a repository, and the clone is a folder with files. If the guest reports a commit all the same, the host drops it.
- **A person can't add a repository later.** They create a new workspace with `--repo`, and copy the files into it.

### Git in other parts

| Part | Without a repository |
| --- | --- |
| [Hydration](#hydration) | The mode is `empty` for a new workspace, and later `restart` or `resume`. The host never sends `fresh` or `build`, an image, or a commit |
| [Workspace images](#workspace-images) | Nothing. afakt doesn't pick one, and never builds one from the files or from a clone in them |
| [The setup script](#the-setup-script) | Nothing. afakt doesn't run a script that turned up in the files, also when a clone has an `.afakt/setup.sh`. The agent can run it, like any other program |
| The [forge's read route](trust.md#reading-from-the-forge) | It never opens. The agent can clone public repositories over the [workload's own network](../workloads/network-egress.md). For a private one, it would need a sign-in, which the workload doesn't have |
| [`git.run`](../workloads/vm-control-api.md#files-and-repository-operations) | [An error](../../../../../../requirements/server/no-git-without-repository.yaml), `no-repository`. It comes from the host, after a look at the record, and the guest doesn't see the call. Git in the container works as always |
| [The patch](#the-patch) from a start commit, and commits as patches | Nothing. The [archive of the files](#the-archive-of-the-files) takes their place, and afakt doesn't make a commit from it |
| `workspaceStatus` and `workspaceDiff` | Later, with launch trees, they compare with [the start of the launch](#launch-trees) |

### Other sources

**At first, a workspace without a repository doesn't start from a folder or an archive.** A person can [copy a folder into a workspace](../../../../../../requirements/command-line-tool/workload-commands/copy-files-in.yaml) that exists, and for most work that's enough. The record can take such a source later. Then only the guest unpacks it, and never the host. The files of another workspace count as hostile, like anything else that a guest wrote.

### Left out

Compared with the earlier design of an empty workspace:

| Part | Now |
| --- | --- |
| The operation `init` of `git.run`, which made a repository in an empty workspace | Dropped, because only the record decides. `git init` in a shell still works, and changes nothing for afakt |
| A clone by the server that gives an existing workspace its repository | Dropped, for the same reason. A new workspace with `--repo` does that |
| The patch of an empty workspace against Git's empty tree, as the way to get the files out | Dropped. It left out each repository inside |
| Commits that nobody pushed, from a repository inside | [Later](#later), as a Git bundle |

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
- **A hydration only takes a digest that the server recorded.** [Trust](trust.md#which-images-a-workspace-may-start-from) says why.

### Picking an image

A new workspace for a repository takes the first that fits (proposed):

1. An image of the start commit.
2. A build of the start commit that's under way.
3. The newest image of the default branch, if [the open question](#open-question) allows it. The hydration then fetches the start commit.
4. A build on demand.

- **An image from another branch serves only its own commit.** [Trust](trust.md#which-images-a-workspace-may-start-from) says why.
- **A new container image or a new toolchain needs a new workspace image** (proposed). A new VM image doesn't. All that it shares with the workspace image is ext4.

### Keeping images

- **It saves time if the worker already has the image.** In tests, the first package of a project passed its tests after 12.7 instead of 24.7 seconds on macOS, and after 12.5 instead of 22.9 seconds on Windows. On Linux, a worker that first had to get an image of 8 GiB was 4.8 seconds slower than without an image. For that reason, workers fetch new images before a launch needs them. That happens in the background, and the record of a launch says whether the image was there (proposed).
- **The worker keeps the newest 3 for each repository and architecture** (proposed). It also keeps each one that a workspace on this host started from, for as long as that workspace exists. That includes a suspended one.
- **The server's registry keeps an image for as long as any workspace needs it.** Another worker can then resume the workspace.

## The setup script

A repository can have an executable `.afakt/setup.sh` at its root. It's for what the agent needs in the tree and Git doesn't track, such as packages.

- **It only runs in a workspace with a repository.**
- **It runs at a build, and again at a hydration from an older image,** if [the open question](#open-question) allows such a hydration. It has to work when its own results are already there.
- **It may change only files that Git doesn't track.** The build checks that, and the report of a hydration says whether it held.
- **It runs as the run user,** in `/workspace` (proposed). `AFAKT_SETUP_PHASE` is `build` in a builder, and `hydrate` otherwise (proposed).
- **It has no forge credential.** Its network follows the rules of the workload.
- **Its output goes to `/context/setup.log`** at a hydration, and the last 4 KiB go into the report.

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
- **A caller sets `time_limit` to `2h`,** the longest one, because the setup counts against it.

**What a cold build costs.** One trial of a local workload on an arm64 Mac, with 4 virtual CPUs and 6 GiB of memory, built `//cmd/afakt` in 137 seconds, then ran the tests of `//internal/domain/...` in 104 seconds. Afterwards, 4.4 GiB of the scratch disk were in use ([tbhb-dev/afakt#1787](https://github.com/tbhb-dev/afakt/pull/1787)). It used a Debian build image. It didn't run the setup script or the whole check.

**`UNPROVEN`: the time, disk, and memory of `af pr check` on a small change in the agents' image,** after the setup script, and whether the image lacks a program that the build needs. One trial on a Mac can measure them, with today's `main`:

1. From a checkout of afakt, create a local workload from the agents' image with `--repo .`.
2. In it, time `.afakt/setup.sh`.
3. Change one line of Go code, commit it, and time `mise exec -- bazelisk run //cmd/af -- pr check`.
4. Read the disks from `afakt workload view`. For memory, watch for a program that the guest's kernel ends.

If the setup and the first check take more than 15 minutes (proposed), the next step is an image with the tools and a filled cache. The [published workspace image](#workspace-images) stays the destination, and [How far along](index.md#how-far-along) says what it waits for.

## Disk and memory for a build

| | A local workload on `main` | A build of afakt |
| --- | --- | --- |
| Virtual CPUs | 4 | The same |
| Memory | 6 GiB, of which the guest keeps 384 MiB from the container | The trial above built and tested a part with it. The whole check is `UNPROVEN` |
| `/workspace` disk | 32 GiB | A copy of the repository with its history and checkout took 521 MiB in a local workload on a Linux host |
| Scratch disk, with the home folder and `/tmp` | 64 GiB | 4.4 GiB in the trial above. The whole check is `UNPROVEN` |
| Free space on the host at the start | 10 GiB | The same. The disks are sparse, and the host needs room for what the build writes |

**The first part changes none of these** (proposed). If the trial runs out of memory, the agent's `workload.resources` asks for more, which comes with [step 4](../agents/spec/steps.md#steps) of the agent design. A full scratch disk breaks a workload, as [Storage in a local workload](../../../../manual/explanation/workloads/storage.md) explains, so the trial watches that disk too.

## Hydration

[Hydration](../../../terms/hydration.md) puts the files into a workspace. The workspace picks the mode of `workspace.hydrate`. The [VM control API](../workloads/vm-control-api.md#workspace) has the call, its fields, and what the guest does in each mode.

| Mode | Used for |
| --- | --- |
| `fresh` | A new workspace from a repository, on an image |
| `empty` | A new workspace without a repository |
| `restart` | A `start` of an `exited` workload, on the same disks (proposed). With or without a repository |
| `resume` | A new workload on the disks of a suspended workspace. With or without a repository |
| `build` | A builder that makes a workspace image |

The API also has the steps, the limits, and what happens after an error. These are the reasons behind them:

- **The answer comes before the setup script.** In modes that fetch something, if [the open question](#open-question) allows a fetch, the host lets the guest read the one repository with afakt's credential during the call. The setup script is code from the repository. By the time that it starts, that path no longer works.
- **After a failed hydration, nobody knows what's on the new disks,** so afakt never uses them again.
- **A person or an agent can often repair a failed setup script,** so that alone doesn't fail the workload.

## First contents of the home folder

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

Changes leave a workspace as patches and as files, and never as a push. If the workspace has a repository, that has no remote, and no host takes a push from a guest.

- **The patch** goes from the start commit to the current files, with `workspaceDiff`. Only a workspace with a repository has one.
- **The [archive of the files](#the-archive-of-the-files)** takes its place without a repository, with `workspace.archive` (proposed).
- **The archive of `/output`** has what an agent left for its caller, with `extractChanges`. It [leaves out the same entries](#entries-that-stay-out) as the archive of the files.
- **Commits as patches** come from `git.run` with `format-patch`, in a workspace with a repository, between a commit that the server recorded and the agent's head. [VM control API](../workloads/vm-control-api.md#files-and-repository-operations) has the rules.

### The patch

Agents may commit as often as they like. These commits are checkpoints, and never leave the guest as commits. The patch has committed and uncommitted changes alike.

`workspaceStatus` and `workspaceDiff` never use the agent's Git folder:

1. As root, the guest makes a temporary Git folder on scratch. It borrows the objects of the workspace, and has an index of its own.
2. It runs `git read-tree` with the start commit, and then `git add -A`. The workspace's ignore rules apply.
3. From that index, it takes out each nested repository that the start commit doesn't have.
4. `git diff --cached --ignore-submodules=none FROM` compares that index with `from`: with `--quiet` for `workspaceStatus`, and with `--binary` for `workspaceDiff`. Without a commit in the command, Git looks for a `HEAD`. The temporary folder has none, and Git would then compare with the empty tree and show each file as added.
5. It deletes the temporary folder.

- **The agent's Git settings have no effect,** and nothing of the agent's runs.
- **Git repositories inside the workspace** aren't in the patch. `nested_repositories` lists them. Without step 3, Git would [put each one in as a commit ID](../../../../../../constraints/git-nested-repository.yaml).
- **`from`** has to be a commit that the guest recorded when it hydrated the workspace, or a [launch tree](#launch-trees). For a tree, the temporary Git folder also borrows the objects in `launch-trees` on the workspace disk. The guest never looks up a name in the agent's refs. `workspaceStatus` doesn't have the parameter, and takes the start commit, or without a repository the last launch tree. Without a repository, only a launch tree works, or Git's empty tree for a workspace that started empty.
- **The host sets the limit for a patch,** and enforces it as for every [tunnel](../workloads/vm-control-api.md#frames).
- **A link in the way to an object is an error.** That's `.git`, `.git/objects`, a folder in it, or a file in one of those, which Git would all follow as root. A `.gitignore` or `.gitattributes` that's a link has no effect, because Git refuses to read it.

### The patch in the first part

In a build, one patch from the start commit to the final files in `/workspace` brings the change back (proposed).

| Question | Choice | Why |
| --- | --- | --- |
| Who makes it | The guest agent, with `workspaceDiff`, when the supervisor asks | The guest has its own Git. It doesn't run a program or a setting of the image, and the host doesn't read a disk |
| When | At the end of each start from a commit, after the last main container and before `shutdown`. Also after a `stop` and after the deadline | The agent's programs have ended by then, and a person can still use work from a failed run |
| How large | 8 MiB and at most 1 minute. After a `stop`, there's only [what's left of the stop](../workloads/lifecycle.md#exit). A larger or later patch doesn't count, not even in part | The limit is far above a change that a person reviews. A part of a patch can still apply |
| Where it goes | The supervisor writes it to the workload's folder, unread. The worker sends it to the server's content store before it reports the end, and keeps it until the server confirms | It's an output, and [content stays out of workflows](../workloads/launchers.md#content-stays-out-of-workflows) |
| How a caller reads it | The result has its size and SHA-256 digest, and `GET /api/v1/agents/{id}/launches/{launch}/patch` returns it | Its callers are those of the result. With a route of its own, the patch doesn't make a read of the result larger |
| How long the server keeps it | As long as the launch's output | One rule for both |

**There's no hydration call yet.** Until there is one, neither `workspaceDiff` nor [`workspace.archive`](#the-archive-of-the-files) waits for `workspace.hydrated`, and the supervisor calls one of the two on today's mounted workspace as soon as the last main container has exited. A workload spec with a `repository` gets `workspaceDiff`, and one without it `workspace.archive`. [The order of the calls](../workloads/vm-control-api.md#order) has the same exception.

**The call exists on both ends of the connection,** though the supervisor doesn't make it yet. [The VM control API](../workloads/vm-control-api.md#workspacediff) says what it does so far.

**`from` is the commit of the copy,** and the supervisor gets its ID from the worker. That's the caller's own commit, under the same ID. The patch applies to it.

| The launch | Outcome | Patch |
| --- | --- | --- |
| The harness succeeds | `succeeded` | Yes. It's empty if nothing changed |
| The harness fails | `failed`, with the harness's reason | Yes |
| Somebody stops it | `cancelled` | Yes, if it arrives before the stop is over |
| It reaches its time limit | `timed-out` | Yes |
| The harness succeeds, and the patch is over the limit | `failed` with `patch-too-large` | No |
| The harness succeeds, and no whole patch arrives | `failed` with `patch-missing` | No |
| Nobody can tell how the harness ended | `lost` | No |

A review that starts from a commit gets a patch too, and can fail for these two reasons as well.

**Without a whole patch, a `delete` of the workload loses the work,** because the first part doesn't keep disks. If the harness didn't succeed, the launch keeps the harness's reason, and the result doesn't have a `patch`.

**A trial of the steps** on a one-commit copy of afakt's repository, made by `repository.sh`, ran them on a Linux host, outside a workload. It changed the copy with a checkpoint commit, uncommitted edits, a deletion, a binary file, a program, and a nested repository. After 1.5 seconds, there was a patch of 4.7 KB. In a new clone, `git apply` on the source commit then gave the same tree as the temporary index.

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
| When | At the end of each start in a workspace without a repository, at the same moment as a patch | [The supervisor keeps it](../../../../../../requirements/supervisor/files-at-end.yaml) also after a failure, a `stop`, or the deadline |
| How large | 256 MiB as a tar file with `zstd`, and at most 1 minute. After a `stop`, there's only [what's left of the stop](../workloads/lifecycle.md#exit). A larger or later one doesn't count, [not even in part](../../../../../../requirements/supervisor/no-part-of-the-files.yaml) | The files of one clone of afakt take 53 MiB, so there's room for only one in the 64 MiB of `/output` |
| Where it goes | The same way as the patch: to the workload's folder, and then to the server's content store | The host counts its bytes, and [never unpacks it](trust.md#the-archive-on-the-host), not even to list its files |
| How a caller reads it | The result has its size, its SHA-256 digest, and the guest's report. `GET /api/v1/agents/{id}/launches/{launch}/workspace-files` returns the archive, and a command of `afakt` unpacks it by [fixed rules](trust.md#unpacking-for-a-person) | A person shouldn't have to unpack it with a program that lacks these rules |
| How long the server keeps it | As long as the launch's output | One rule for all |

**What's in it:**

- **Regular files, folders, and relative links that stay inside.** The target of a link may have a `..`, as long as it doesn't lead out. A file with more than one hard link is in it once for each name.
- **The files of the repositories inside,** as on the disk, with uncommitted changes.

**What isn't:**

- **No file that a `.gitignore` in the workspace excludes.** Otherwise, the output of one build could push the work over the limit. The report counts them. The patch and the list of changed files leave them out too.
- **Nothing that afakt [refuses to unpack for a person](trust.md#unpacking-for-a-person),** as the next section says.

#### Entries that stay out

[One forbidden entry ends the unpacking](trust.md#unpacking-for-a-person) of a whole archive, so a copy of a folder with a clone in it would always fail. [The guest prevents that](../../../../../../requirements/workload/only-what-unpacks.yaml). It leaves out such entries from each archive that it makes, whether for `workspace.archive`, for `extractChanges`, or for `fs.read` with `archive` or with more than one path. `left_out` in the answer has their number.

- **[No `.git`](../../../../../../requirements/workload/no-repository-in-archive.yaml), at any depth,** in upper or lower case, and no matter whether it's a folder, a file, or a link. That includes the other spellings that Git refuses, such as `git~1`. A `.git` from a hostile guest can run a program as soon as somebody calls `git status` next to it. An honest one can have a credential in the address of a remote.
- **No folder that Git [takes for a repository without that name](../../../../../../constraints/git-repository-by-content.yaml),** such as a bare clone. The guest compares the names in a folder without case, and checks the top folder too. If that's a repository itself, the archive is empty (proposed).
- **No absolute link, link that leads out, device, socket, or pipe.** A Python environment has such links, for example.
- **Only one of two names that differ in nothing but their case** (proposed). Most Macs and Windows computers can't keep both in a folder.

`/output` and the files that a person copies keep what a `.gitignore` excludes, because somebody asked for that folder.

#### Report and limits of the archive

**The report** comes with the answer. It's the guest's word:

| Field | Meaning |
| --- | --- |
| `repositories` | Up to 256 repositories inside. Each has its `path`, its `commit` if there is one, and `unpushed`, the number of commits that no branch of a remote in that clone has. The address of a remote isn't there, because it can hold a credential |
| `ignored_files`, `left_out` | The number of files that a `.gitignore` excluded, and of entries that [each archive leaves out](#entries-that-stay-out). A folder counts once, with everything in it |

**The archive loses commits that nobody pushed,** and other branches and stashes. It has the files of the last state, and `unpushed` shows that there was more. To hand over commits, an agent can write patches to `/output`. [Later](#later), the guest makes a bundle for each repository.

**A launch without a whole archive** ends like one without a whole patch. If the harness succeeded, the launch is `failed` with `workspace-files-too-large` or `workspace-files-missing`, and the answer is still in the result.

**The content store has to grow for this.** Today it holds [512 MiB in all](../08-crosscutting-concepts.md#sources-of-truth), so two full archives, and then it refuses everything else too. The step that sends the archive also raises that limit, and deletes an archive with its launch.

`UNPROVEN`: how long a guest takes to pack and send 256 MiB. The size of 53 MiB is the tree of afakt's repository at one commit, with 28,703 files and 357 MiB unpacked, after `zstd` at level 3 on a Linux host.

### Launch trees

Launch trees come later, with the second launch of a workspace.

**A comparison starts from a commit, or from the state at the start of a launch.** A workspace without a repository only has the second kind. For its first launch, that state is nothing, and each file counts as added. For a later one, it's what the launch before it left.

`workload diff --from` can show the changes of one launch, when a workspace serves more than one (proposed). Before each launch but the first, the worker requests the state of the files with `record_tree`, in the call that writes `/input` and `/context`. The guest stores it as trees and files in `launch-trees` on the workspace disk, outside the overlay, so that a suspend keeps it.

- **The worker keeps the first tree of a launch,** so a repeated call can't change it.
- **It isn't a copy of the repository.** It has trees and files, but neither commits nor refs. If the workspace has a repository, that's still the only one that afakt knows in the guest.
- **It's the guest's word.** Nothing that makes a commit uses it, and nothing outside the workload rests on it.

**Without a repository** (proposed):

- **`workload diff` compares with the start of the last launch,** and `--from` picks an earlier one. If the workload runs without an agent, it's the start of the workload.
- **The tree has the same files as the archive,** so also those of the repositories inside. The guest lists the files and puts each into the index by itself. `git add -A` would only put in the commit ID of each repository. In a trial with Git 2.53.0, this gave the right list after a change, a new file, and a deletion.
- **Git is only a tool inside the guest,** and nobody has to know about it. Its folder is outside `/workspace`. Hooks, `core.fsmonitor`, and all configuration from the workspace are off. In the same trial, the settings of a clone inside had a program for `core.fsmonitor` and one for a filter, and neither ran.
- **What a person copies in isn't a change of the workload.** The guest adds only these paths to the tree. [The list of changed files](../../../../../../requirements/command-line-tool/workload-commands/changed-files.yaml) requires that.
- **At the end of a workload,** the supervisor calls only `workspace.archive`, for [the archive](#the-archive-of-the-files), and not for this comparison. [The list of changed files](../../../../../../requirements/command-line-tool/workload-commands/changed-files.yaml) has to work after the end too. For a workspace without a repository, that comes with launch trees.

### At the end of a workload

`afakt workload diff` on an `exited` workload shows the patch that the supervisor stored at the [end of the workload](../workloads/lifecycle.md#exit), and on a suspended workspace too (proposed). Without a repository, there's no patch, and the output refers to the command that unpacks [the archive of the files](#the-archive-of-the-files). A comparison after the end comes later, with [launch trees](#launch-trees).

What becomes of the patch, the archive of the files, and the archive of `/output` belongs to the design for agents. Whatever makes a commit from it applies it to its own copy of the repository at the start commit, and checks it there. The host never applies it to the workspace's files.

## Open question

**May a hydration start from an older image, and fetch the rest from the forge?** An image of the exact commit is often missing, because a build takes minutes. The fetch then needs afakt's token, through the [forge's read route](trust.md#reading-from-the-forge), which would be its second use besides the builder's clone. Recommendation: yes, from the newest image of the default branch only, and the hydration runs the setup script again. Only without any image does afakt build one first.

- **With a yes,** a new commit starts after a fetch and the setup script, and the forge's token also serves a hydration, only while afakt's own fetch runs.
- **With a no,** each new commit waits for a whole build, and the refs that a launch fetches beside its commit have to be in the image, which makes images for each launch and not for each commit.

[The first part](index.md#the-first-part) doesn't depend on the answer, because it has no workspace images and no fetch.

## Later

- **Submodules and Git's Large File Storage.** A hydration refuses a repository with either.
- **A cache image for each repository,** such as for Bazel, read-only beside the workspace image.
- **Other private repositories for the agent,** read-only, through the forge's read route. Only in a workspace with a repository, because the route never opens for the other kind.
- **A Git bundle for each repository inside,** made in the guest, for commits that nobody pushed. A bundle only has objects and refs, so it has no hooks and no settings.

## Tests that have to pass

- A build whose setup script changes a file that Git tracks publishes nothing.
- The archive of a workspace without a repository has each file that the work made, and works without Git in the container's image. It has the changed files of two clones, and a search for `.git` finds nothing. The report has both clones with their commits.
- A copy of `/workspace` from a workspace with a repository arrives on a person's computer, and so does an `/output` with a clone and a Python environment in it. Neither has a `.git` or an absolute link, and the command prints the number of entries that it left out.
- Without a hydration call, a workload whose spec has a `repository` ends with a patch, and one without it with an archive.
- After `git init` and a clone in such a workspace, `git.run` still answers `no-repository`, and the forge proxy still refuses each request for the token. A planted `.afakt/setup.sh` doesn't run at the next start.
- The comparison of a second launch has what that launch changed, also in a clone, and nothing from the first launch.
- A patch with checkpoint commits and with uncommitted changes has both, and leaves out a repository inside the workspace.
- First contents of the home folder: a copy that somebody interrupts, followed by a second try. A resume that doesn't copy. The warning for files of another user.
- A hydration that fails doesn't leave a disk that a later workload uses.
