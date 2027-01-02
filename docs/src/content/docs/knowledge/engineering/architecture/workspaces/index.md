---
type: Index
title: Workspace architecture
description: The short overview of workspaces, with their pages and the code that `main` has for them today.
status: draft
updated: "2026-12-31"
tags: [afakt, workspaces, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workspace architecture

A **workspace** is the volume of a workload for the project's files, at `/workspace`. It starts empty or from Git. The next instance gets the same files, and a delete of the workload deletes them. [The workspace volume](volume.md) has the rules. These pages describe the planned design, and [On main](#on-main) says what the code does today.

| Page | Covers |
| --- | --- |
| [The workspace volume](volume.md) | The volume, its sources and first instance, other volumes inside it, the patch, deletion, and prebuilt workspaces |
| [Contents](contents.md) | What's on the disks, the toolchain of a build, how changes come out, the draft faults, and what's known for workspace images |
| [The stored format of disks](suspend-and-resume.md) | How afakt cuts, compresses, and encrypts stored copies, and the checks before attaching a disk |
| [Trust](trust.md) | What a hostile guest can do with a workspace, and why the host never mounts or reads the file system on a disk that a guest wrote |

**A private repository needs an entry of [`credentials`](../../../rfcs/0009-credential-brokering/rules.md#git-volumes)** in the workload's spec. Its first clone uses the same entry as a later `git fetch`, and the workload's proxy adds the token to both (planned).

## On main

This comes from reading the code:

- **A local workload has one disk for `/workspace`,** a copy of a blank template. The guest formats it at the first boot, once the host has checked that the copy has only zeros (`formatsWork` and `firstBoot` in `internal/adapter/outbound/vmprovider/main.go`). [Storage in a local workload](../../../../manual/explanation/workloads/storage.md) describes it for users.
- **`create --local --repo PATH` copies the checked-out commit into `/workspace`,** with its history, and leaves `HEAD` detached. The host sends a Git bundle to a shell script in the guest, over `exec` (`internal/app/workload/repository.go`). There's no `workspace.hydrate` yet.
- **`delete` removes the disk with the workload.** The database has no table for workspaces. Nothing used the old one, and `internal/adapter/outbound/store/*/migrations/0019_drop_unused_tables.up.sql` drops it.
- **[`workspaceDiff`](../workloads/vm-control-api.md#workspacediff) is in the guest's API.** At the end of an instance from the server that started from a commit, the supervisor calls it and keeps the patch in the instance's folder, which the server doesn't get yet. `workspace.checkout` is in the API too, and no host sends it.
- **Images run only as user 1000** (`internal/adapter/outbound/vmprovider/launch.go`).
