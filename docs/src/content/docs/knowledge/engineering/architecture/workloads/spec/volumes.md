---
type: Architecture
title: Workload volumes
description: The kinds of storage that the containers of a workload mount, how long each one lasts, and the files that a launcher can add.
x-afakt-id: 01mb13taa4fp9vpt3bp4n45fbr
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T14:38:37Z"
tags: [afakt, workloads, architecture]
sidebar: {label: Volumes, order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workload volumes

A volume is storage with a name, and containers mount it. These are the kinds:

| Kind | Contents | Lifetime |
| --- | --- | --- |
| `workspace` | `/workspace` and `/output` | The workspace. A stop and a suspend keep it |
| `home` | The whole home folder. It starts with a copy of that folder from the default container's image | The workspace. A stop and a suspend keep it. A start can have a new one, as each launch of an agent does |
| `run_files` | `/input` and `/context`, read-only. afakt writes them before the main process starts | One start of the workload |
| `scratch` | A folder that starts with the image's files at that path | The workload. A stop keeps it, and a suspend doesn't |
| `image` | The files of an image, by digest. Unless the mount is read-only, changes go to scratch | The workload |

- **Main containers get the `workspace`, `home`, and `run_files` volumes by default.** Other containers only get what the spec lists, because a database has no use for the source code. The [editor](../network-ingress.md#container-of-the-editor) has a home folder of its own.
- **Containers don't share `/tmp` and `/var/tmp`.** Each has its own, on the scratch disk.
- **A scratch volume can hide part of the home folder.** A mount at `~/.cache/bazel` keeps a large cache out of what a suspend saves.
- **afakt doesn't lock the workspace** when more than one container writes to it. The status shows which containers can write.
- **Only the guest agent mounts disks.** The host attaches them (at the boot or later). The guest never fetches an image, so a volume can only use a disk that the worker already has.

[VM disks](../vm-disks.md) has the disks behind the volumes, and [Container filesystem](../container-filesystem.md) has what a container sees.

## Files of a launcher

A program can need files outside `/input` and `/context`, such as its settings. For that, a launcher passes `files` (proposed). The API of workloads doesn't have this field yet.

| Part | Rule |
| --- | --- |
| Number and size | Up to 32 files and 1 MiB together |
| `path` | Follows the [rule for paths](rules.md#rules). The guest replaces a file that's there |
| Content | A reference to stored content, with its digest |
| `owner` | `root` or `run`. A file of `root` gets the mode `0644`, and one of the run user gets `0600` |
| Folders that are missing | The guest makes them with the same owner, and the mode `0755` or `0700` |
| When | Before each start of the main process, in the default container. If the guest can't write a file, the start fails before the process runs |

The guest never follows a symbolic link on the way to a path, because an earlier program may have left one. The main process can't change or replace a file of `root` if every folder on its path belongs to `root` too. In a folder of its own, it could replace the file.
