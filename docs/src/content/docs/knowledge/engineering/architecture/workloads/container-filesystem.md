---
type: Architecture
title: Container filesystem
description: Where the files of a container come from. Covers each path and its disk, the read-only root, temporary files, the home folder, volumes, and full disks.
x-afakt-id: 01mag7azsxexc9nrvc2c1bb06d
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T02:32:22Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-23T02:32:22Z"
tags: [afakt, workloads, architecture]
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Container filesystem

A container sees one tree of files, but the files come from different places. Some come with the image. Others are the user's work, or exist only in memory. For each path, this page says what's behind it and who can write there.

Every writable path belongs to a known disk. That way, it's clear what a [park](lifecycle.md) saves. Tools keep their usual paths, without settings for afakt. The guest has a disk of its own that containers can't write to, and a program that fills its disk doesn't stop the workload.

[Workload model](model.md) defines the volumes and the other terms. [VM disks](vm-disks.md) describes how the host makes and attaches the disks, and which folders they have in the guest.

![The paths of a container, grouped by what's behind them. The image disk is read-only and gives the root. The scratch disk has the writable layer of the root, /tmp, /var/tmp, and scratch volumes. The workspace disk has /workspace and /output. The home disk has the home folder. The system disk has /input and /context, which are read-only for the container. Memory has /run and /dev/shm.](./container-filesystem.d2)

## Disks

| Disk | Contents | After a park |
| --- | --- | --- |
| Image | The files of the image, read-only. One disk for each image | Attached again |
| Scratch | Writable layers of the containers, `/tmp`, `/var/tmp`, scratch volumes, Docker's data | Starts empty |
| Workspace | `/workspace` and `/output` | Kept |
| Home | The home folder of the run user | Kept |
| System | Files of the guest itself, the output of commands, `/input`, `/context` | Starts empty |

[RFC 0001](../../../rfcs/0001-workload-storage/index.md) proposes the system disk and the sizes. By default, the workspace has 32 GiB, and home and scratch have 16 GiB each. The system disk always has 2 GiB. A spec sets the other sizes in `resources.disks`, as [Workload model](model.md) describes.

## Paths

| Path | Behind it | Options | Who can write |
| --- | --- | --- | --- |
| `/` | The image disk. If it's writable, changes go to scratch | Read-only in the preset `strict` | In `standard` and `privileged`, whoever the file permissions allow |
| `/tmp`, `/var/tmp` | Folders on scratch, one pair for each container | `nosuid`, `nodev` | All users |
| `/workspace` | The workspace disk | `nosuid`, `nodev` | The run user |
| `/output` | The workspace disk | `nosuid`, `nodev` | The run user |
| The home folder | The home disk | `nosuid`, `nodev` | The run user |
| Scratch volumes | Folders on scratch | `nosuid`, `nodev` | The owner of the image's folder, or the run user |
| Image volumes | An image disk. If it's writable, changes go to scratch | `nosuid`, `nodev` | The run user, unless it's read-only |
| `/input`, `/context` | The system disk | Read-only | afakt, before each launch |
| `/run` | Memory, 64 MiB | `nosuid` | Root |
| `/run/user/1000` | Part of `/run` | Mode 0700 | The run user |
| `/dev/shm` | Memory, a quarter of the guest's | `nosuid`, `nodev`, `noexec` | All users |
| `/etc/passwd`, `/etc/group`, `/etc/hosts`, `/etc/hostname`, `/etc/resolv.conf`, and the certificate bundle | Files that the guest agent makes, in memory | Read-only | Nobody |
| `/.afakt/bin`, `/.afakt/ca`, `/.afakt/addons` | Memory | Read-only | Nobody |
| `/.afakt/harness` | The disk with the agent's harness | Read-only | Nobody. The guest agent mounts it for each launch |
| `/.afakt/ctl`, `/.afakt/tasks` | Memory, and the system disk for the logs | Mode 0700 | `afakt-container-init` |
| `/proc`, `/sys`, `/dev` | The kernel | [Set by containerd](https://github.com/containerd/containerd/blob/fcd43222d6b07379a4be9786bda52438f0dd16a1/pkg/oci/mounts.go) | See [Container hardening](container-hardening.md) |

- **Which containers get which:** main containers and the editor get `/workspace`, `/output`, `/input`, `/context`, and the home folder without asking. Others get the ones in their spec. The remaining rows apply to every container.
- **`nosuid`** turns `setuid` programs off, and **`nodev`** device files. The image doesn't have the two options, so `sudo` from the image can work where the [preset](security-presets.md) allows it.
- **Programs can run from every disk.** `go test` builds a program in `/tmp` and starts it from there. Mounting `/tmp` with `noexec`, as some guides recommend, breaks that. Whoever can write to the home folder can run programs of their own anyway.
- **Folders of the host aren't available.** Each path is on a disk of the workload, or in its memory.

[Lifecycle](lifecycle.md) has a table of what each path keeps after a stop, a park, and a delete.

### Root filesystem

The image is a read-only disk. containerd puts a writable layer on top, in an [overlay](https://docs.kernel.org/filesystems/overlayfs.html).

**In `strict`, the whole root is read-only.** An agent loses nothing with that, because Landlock wouldn't let it write there anyway. In return, each file that it changes is on one of the disks in the preceding table. The field `read_only_root` changes the setting for one container.

**In `standard` and `privileged`, the root is writable.** The images of web servers, for one, write to it when they start. A package that you install there stays until the workload parks.

**A read-only root still has a writable layer.** `runc` has to create folders such as `/workspace`, where the image doesn't have them. It [does that first](https://github.com/opencontainers/runc/blob/a78754feb393d108d3da36700decf1e228a53a7f/libcontainer/rootfs_linux.go), and then makes the root read-only.

### Files in `/etc`

A read-only root means that afakt can't change files there either. The guest agent writes new ones instead, and mounts each over the image's:

- **`passwd` and `group`** have the image's entries, plus the run user if the image has no user with ID 1000. This user has the name `run` and the home folder `/home/run`.
- **`hosts` and `hostname`** have the hostname of the workload.
- **`resolv.conf`** points to the guest agent's name server. See [Network egress](network-egress.md).
- **The certificate bundle** has the image's certificates and afakt's. See [Container images](container-images.md).

### Temporary files

`/tmp` and `/var/tmp` are on scratch, not in memory. Builds write gigabytes there, and that memory would be missing for the programs.

- Both are empty when a workload starts, and nothing cleans them up before its end. A launch can see files that an earlier one left there.
- `TMPDIR` isn't set, and tools use `/tmp`.
- Containers don't share them. To share files, use a scratch volume.

`/dev/shm` is in memory, for programs that share memory through files. Its default size in Docker and containerd is 64 MiB, and [browsers run out of that](https://playwright.dev/docs/docker). A quarter of the guest's memory is a provisional size. It only takes up what's in it.

The variable `XDG_RUNTIME_DIR` points to `/run/user/1000` (proposed). Tools put sockets and locks there, as its [specification](https://specifications.freedesktop.org/basedir-spec/latest/) says. Without it, they would use the home folder, and a park would save those files.

## Home folder

**The whole home folder is on the home disk, and a park keeps it all.** Caches such as `~/.cache` and `~/.npm` stay too. afakt has no list of folders that belong to tools, because it would always miss some.

It's the home of the **run user**, at the path that the image's `/etc/passwd` has for ID 1000. In a development container, that could be `/home/vscode`.

- **Root's home, `/root`, is part of the root filesystem,** and a park drops it. Whoever works as root should keep files in the workspace.
- **Other users of an image,** such as `postgres`, have their home where the image puts it. It's on scratch, unless a volume is there.

### First contents

A new home disk is empty. Mounting it would hide what the image has in that folder, and a shell configuration or a version manager would be missing. To avoid that, the guest agent copies the image's home folder to each new disk:

1. First, it adds up the size. If it's more than half the disk, `container.create` fails with `home_seed_too_large`, and the message has both sizes.
2. The files go to `home.partial/` on the disk. The copy keeps permissions, numeric owners, links, and extended attributes. It doesn't follow symbolic links, and skips devices and sockets.
3. Once all data is on the disk, the guest agent renames the folder to `home/`. Next to it, it writes `seed.json`, with the digest of the image and the path.
4. afakt's own files for Git and the harness come after that, and replace the image's.

- **The image is the one of the default container.** Other containers that mount the home folder see the same files. If their image has other ones there, the mount hides them, and `afakt workload view` says so.
- **It happens once in the life of the disk.** If the disk has a `seed.json`, the guest agent skips the copy, even if the image is newer. After a crash halfway, only `home.partial/` exists. The next attempt deletes it and starts again.
- **The user can't change the marker.** The disk's own root belongs to root, and only `home/` is in the container.
- **If the files belong to another user,** the copy keeps that owner. `afakt workload view` shows a warning then.
- **A [builder](model.md) has no home disk.** Its home folder is on scratch, with the same first contents.

**Why a copy, and not an overlay?** An overlay would be faster to set up, but its writable layer only fits the exact image under it. A home disk has to work with the next image too.

## Scratch volumes

A scratch volume is a folder on the scratch disk at a path of your choice. It has these uses:

| Use | Example |
| --- | --- |
| Keep a large cache out of what a park saves | `~/.cache/bazel` |
| Let an agent write to a folder of the image | `/go` |
| Share files between containers | A socket folder |
| Data of a database that nobody needs later | `/var/lib/postgresql` |

```json
{
  "volumes": [{"name": "bazel", "scratch": {}}],
  "containers": [
    {"name": "main", "image": "ubuntu:26.04",
     "mounts": [{"volume": "bazel", "path": "~/.cache/bazel"}]}
  ]
}
```

- **It starts with the image's files at that path,** as a new Docker volume does. The copy works like the one for the home folder.
- **If more than one container mounts it,** the first in the start order fills it (proposed).
- **A mount is also a permission.** Commands and launches may write to it, in every preset.
- **`~/` is the home folder of the container's `user`.** For most containers, that's the run user. A container that runs as `postgres` gets the home of `postgres`.
- **It has no size of its own.** The spec refuses a `size` field, because nothing could enforce it yet. The limit is the scratch disk.
- **It's a separate file system.** A tool that links files between the home folder and a volume in it has to copy them. Most do that by themselves.

**Bazel** is the first case for one. Its output folder is `~/.cache/bazel` [by default](https://bazel.build/remote/output-directories), and it's large and easy to build again. A template for a Bazel project puts a scratch volume there. That doesn't take a flag for Bazel. Without the volume, everything works, and a park takes longer.

## Image volumes

An image volume shows the files of a second image at a path. Its main use is a **toolchain snapshot**. Such an image has the downloaded modules of a Go project in it, or the packages of another language.

Tools want to write to their caches. A writable image volume is an overlay, with the image under it and a layer on scratch on top. The tool finds its cache full, can add to it, and a park saves none of it. The volume goes to the path where the tool looks anyway, such as `~/go/pkg/mod`.

[Container images](container-images.md) describes how such an image comes about.

## Order of mounts

1. When the guest boots, it has the system disk and the disks of the images. The others can arrive later, when someone claims the virtual machine, and the guest agent mounts them. It fills the workspace first.
2. For the default container, it fills the home disk, if it's new.
3. For each container, it makes the folders on scratch, and fills the scratch volumes.
4. containerd builds the container's tree. Parents come before children: the home folder first, then a volume in it.
5. `afakt-container-init` creates `/run/user/1000`.
6. Before each launch, afakt writes `/input` and `/context` again.

**At a park,** the guest agent goes the other way. It unmounts the volumes in the home folder first, then the home disk. Before that, it tells the disk which blocks are free, so that the park doesn't save deleted files. [Lifecycle](lifecycle.md) has the other steps.

### Access from outside

**When afakt opens a file in a container from outside,** as `afakt workload fs` does, it can't trust the path. A symbolic link in the container could point to a file of the guest. The guest agent opens it with [`openat2`](https://man7.org/linux/man-pages/man2/openat2.2.html) and `RESOLVE_IN_ROOT`, and the kernel then treats the container's root as the top.

## Full disks

| Full | What happens |
| --- | --- |
| Scratch, workspace, or home | The write fails with `No space left on device`. The workload goes on, and commands can still run and delete files |
| `/dev/shm`, `/run` | The same. The memory counts for the container |
| System | Only afakt writes there, within [limits](command-execution.md). If it's full, that's a bug in afakt |

- **One container can fill scratch for all.** There's no limit for each folder. `afakt workload view` shows how much each container and each volume uses. The numbers come from the guest, and are only as trustworthy as the guest.
- **`afakt workload view` warns** when the home disk is 80% full.
- **ext4's reserve for root isn't a safety net.** In a test, a normal user could use it up through an overlay.

## Other failures

| Situation | Result |
| --- | --- |
| The image's home folder is too large | `home_seed_too_large`. Take a larger home disk, or a smaller image |
| Scratch has no space for the first contents of a volume | `container.create` fails with `scratch_full` |
| A container's `user` isn't in the image | `unknown_user` |
| The home folder in the image belongs to another user | A warning. The run user may not be able to write to it |
| A program can't write to the root in `strict` | `Read-only file system`. Use a scratch volume, or `read_only_root: false` |

## In the first iteration

| Topic | Now |
| --- | --- |
| Disks | A work disk and a scratch disk, with 2 GiB each. The guest's own files are on scratch too |
| Full scratch disk | It stops commands for the whole workload. [Issue 646](https://github.com/tbhb-dev/afakt/issues/646) tracks this, and the system disk solves it |
| `/tmp`, `/var/tmp` | Part of the container's root |
| Root | Writable. Processes run as user 1000 |
| `/workspace` | Empty at the start. Results are in `/result` instead of `/output` |
| Home folder | Part of the root. No disk of its own, and no parks |
| Volumes, `/input`, `/context`, `/.afakt` | None |
| `/dev/shm` | 64 MiB |

[Workload storage](../../../../explanation/workloads/storage.md) describes the disks of local workloads today. The system disk comes after networking, and the sizes follow it.

## Open questions

- **Does the guest get its own disk, and are the default sizes right?** RFC 0001 is still a draft. The recommendation is yes, with 32, 16, and 16 GiB as first guesses for the workspace, home, and scratch. Nobody has measured how large home folders get.
- **How large should `/dev/shm` be?** The recommendation is a quarter of the memory. Half would leave some workloads close to running out. A test with a heavy web page should decide.
- **Do Landlock's rules for the home folder also cover an overlay in it?** The kernel's documentation suggests that they do. A test has to confirm it before toolchain snapshots depend on it.
