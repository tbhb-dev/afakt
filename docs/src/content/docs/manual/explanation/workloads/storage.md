---
type: Overview
title: "Storage in a local workload"
sidebar:
  label: Storage
  order: 3
description: Where a workload's files are, how much room they have, and what's left on your computer after you delete it.
tags: [afakt, workloads, storage]
status: stable
updated: "2026-12-25"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Storage in a local workload

A workload has its own disks. They start empty, and deleting the workload deletes them. Your own files stay outside.

## Where commands can write

| Folder | Default room | Use it for |
| --- | --- | --- |
| `/workspace` | 32 GiB of its own | Your work |
| `/home/agent`, `/tmp` and `/var/tmp` | 64 GiB, shared with the guest's own system and all command output | Small files |
| `/dev/shm` | 64 MB, in memory | Small files that need to be fast |

Files stay there between commands. What one `exec` writes, the next can read.

Commands run as user 1000. Only root can change the rest of the container, and `exec` and `shell` never run as root. That rules out installing packages with `apk`.

Package managers keep their caches in the home folder, so move large ones to `/workspace`. Set `XDG_CACHE_HOME` for uv and for Go's build cache, or `npm_config_cache` for npm. `exec` doesn't pass on your own variables, so set them in the command, as in `env XDG_CACHE_HOME=/workspace/.cache COMMAND`.

## Disks

| Disk | What's on it | Access |
| --- | --- | --- |
| Base | The guest's own Linux system | Read-only |
| Image | The files of the container image | Read-only |
| Scratch | Changes to that system and to the image, the home folder, `/tmp`, `/var/tmp`, and command output | Read and write |
| Workspace | `/workspace` | Read and write |

**A full `/workspace` is easy to fix.** The command that filled it gets an error, and the next one can delete files to make room.

**A full `/tmp` or home folder breaks the workload.** The guest and containerd need room on the same disk to run any command. Without it, `exec` hangs or fails, even for the command that would delete the files. A shell that's already open can still delete them. An `exec` that fails may have deleted them too, so try another command. Otherwise, delete the workload. Put large files in `/workspace` instead.

**Command output fills the same disk.** The guest keeps everything that commands and shells print until you delete the workload. If the output fills the scratch disk, commands hang or fail, and you have to delete the workload. Write large output to a file in `/workspace` instead. A `| head` behind `afakt workload exec` doesn't help, because the command in the workload still runs and prints.

When a workload starts, `afakt` checks that the scratch disk is empty before it copies it, and refuses to start if there's any data. It then checks the copy too.

## Disk space

By default, the workspace disk has 32 GiB and the scratch disk has 64 GiB. Use [`create`](../../reference/commands/afakt/afakt-workload-create.1.md#options) or [`run`](../../reference/commands/afakt/afakt-workload-run.1.md#options) with `--disk workspace=64GiB` or `--disk scratch=32GiB` to set a size at launch. Sizes round up to a power of two, from 2 GiB to 1 TiB per disk. [`view`](../../reference/commands/afakt/afakt-workload-view.1.md) shows the sizes. Your computer stores only the parts that have data. A new workload takes about 150 MB, most of it for images. With [`create --repo`](../../reference/commands/afakt/afakt-workload-create.1.md#options), `/workspace` holds the bundle during the copy, then the unpacked Git objects and checked-out files. The disk stays at that size even after deleting files, until you delete the workload. Because running workloads need room to grow, `create` and `run` refuse to start another one when the disk has [less than 10 GiB free](../../reference/commands/afakt/afakt-workload-create.1.md#exit-status).

Scratch and workspace begin as copies of empty disks in the shared assets folder. macOS makes such a copy without duplicating any data. It's quick, and takes no room. This works on the Apple File System. On Linux, afakt shares blocks where the file system supports it, or copies only the parts that have data.

## After you delete a workload

`afakt workload delete` removes the workload's folder and the disks in it. You can't get the files back. To keep one, copy it out first, while the workload's main process [still runs](../../reference/commands/afakt/afakt-workload.1.md#description):

```sh
afakt workload exec --local "$id" -- cat /workspace/report.txt >report.txt
```

For code, [take out a patch and read it first](../../guides/workloads/take-work-out.md), because it can run with your rights on your Mac.

Some files stay for the next workload:

- **Empty disks,** in `~/Library/Application Support/dev.afakt/`. They take almost no room.
- **Downloaded images,** in `~/Library/Caches/dev.afakt/`, about 100 MB at first. For a new version, `afakt` downloads [only some parts again](../../reference/commands/afakt/afakt-workload-create.1.md#description).
- **Image disks,** in the `images` folder there, one for each container image that you have used. Workloads share them. You can delete the folder yourself while no workload is starting. `afakt` downloads what it needs again.

`afakt` keeps the downloads and image disks under 50 GB together. When `create` or `run` finds more, it deletes unused files in order of when they were last used, starting with the oldest. A local workload protects its images while its supervisor runs. Once the supervisor ends, a later cleanup can delete those images unless another workload still uses them.

If [`AFAKT_STORAGE_ASSETS`](../../reference/commands/afakt/afakt-workload.1.md#environment) or `storage.assets` names a folder, the empty disks are there. The downloaded images stay in the cache.

Earlier versions kept each virtual machine image as a `.tar` file, in the cache folder or in the folder for the empty disks. `afakt` doesn't read these files anymore, so you can delete them.
