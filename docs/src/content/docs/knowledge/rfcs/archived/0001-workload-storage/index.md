---
type: RFC
title: Workload storage
description: Proposed a disk of its own for the guest, and sizes that people can set for a workload's other disks.
x-afakt-id: 01mag0bt6bfsx8qdztk177x83z
x-afakt-label: RFC-0001
x-afakt-rfc-status: retired
x-afakt-rfc-outcome: completed
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:11:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: medium
      at: "2026-12-22T23:11:00Z"
x-afakt-relations:
  superseded-by: [../0008-workload-objects/index.md]
tags: [workloads, storage]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workload storage

This RFC proposed a small system disk for the guest, which containers can't write to, so that a command that fills a disk doesn't stop the workload. It also proposed that people set the sizes of the workspace, home, and scratch disks in `resources.disks`.

The operator decided its points. The design is now in the architecture, and only those pages get updates:

| Part of the proposal | Page |
| --- | --- |
| Why the guest has a disk of its own, and the alternatives | [VM disks](../../../engineering/architecture/workloads/vm-disks.md#a-disk-of-its-own-for-the-guest) |
| The disks, what's on each, their folders, and warm virtual machines | [VM disks](../../../engineering/architecture/workloads/vm-disks.md#disks) |
| The paths of a container, with `/tmp` and `/var/tmp` | [Container filesystem](../../../engineering/architecture/workloads/container-filesystem.md) |
| Sizes, their defaults, `resources.disks`, and `--disk` | [VM disks](../../../engineering/architecture/workloads/vm-disks.md#sizes) and [Workload resources](../../../engineering/architecture/workloads/spec/resources.md) |
| Space on the host | [VM disks](../../../engineering/architecture/workloads/vm-disks.md#space-on-the-host) |
| What happens when a disk is full | [VM disks](../../../engineering/architecture/workloads/vm-disks.md#a-full-disk) |
| Limits on command output | [Command execution](../../../engineering/architecture/workloads/command-execution.md) |
| Stored copies, and how long afakt keeps a disk | [Storage](../../../engineering/architecture/workloads/storage.md) |
| The order of work | [VM disks](../../../engineering/architecture/workloads/vm-disks.md#in-the-first-iteration) |
| The tests before the build | [VM disks](../../../engineering/architecture/workloads/vm-disks.md#tests) |

[RFC 0008](../0008-workload-objects/index.md) replaced some parts. afakt keeps the scratch disk for the next instance, `/input` and `/context` aren't fixed folders anymore, and nothing parks a workload.

## Decisions

| Date | Who | Decision |
| --- | --- | --- |
| 2026-12-21 | The operator | A container's `/tmp` is on the scratch disk, not in memory |
| 2026-12-22 | The operator | `/tmp` and `/var/tmp` don't share a disk with the guest, and people can set disk sizes |
| 2026-12-25 | The operator | The guest gets a disk of its own |
| 2026-12-25 | The operator | All sizes go in `resources.disks`, with `--disk NAME=SIZE` |
| 2026-12-25 | The operator | Sizes round up to powers of two |
| 2026-12-25 | The operator | The first defaults are 32 GiB for the workspace, 16 GiB for home, and 64 GiB for scratch |
| 2026-12-25 | The operator | `create` refuses when the host has less than 10 GiB free. The number is a guess |
