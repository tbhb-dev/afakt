---
type: CLI Reference
title: afakt-vmimage(1)
sidebar:
  label: afakt vmimage
  order: 7
description: Manage the VM images on this machine.
tags: [afakt, cli, vm-images]
status: stable
updated: "2026-12-22"
generated:
  - role: generated
    harness: claude-code:2.1.346
    model: anthropic:claude-sonnet-5-6
    surface: sdk-cli
    at: "2026-12-22T21:08:00Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-vmimage(1)

## Name

afakt-vmimage - manage the VM images on this machine

## Synopsis

```text
afakt vmimage list [--json]
afakt vmimage view DIGEST [--json]
```

## Description

A VM image is the kernel and its system that a workload boots. `afakt workload create` downloads one and keeps it. Container images, such as Alpine, aren't part of this group.

The commands read files on this machine, and use neither the network nor a server. They don't take `--local`.

No command removes an image yet. To remove one by hand, delete its file, named `ARCHITECTURE-DIGEST.tar`, from the folder for images. Do this only while no `afakt workload create` is running, because a create can fail if its image goes away.

## Commands

[`afakt vmimage list`](afakt-vmimage-list.1.md)
: List the VM images.

[`afakt vmimage view`](afakt-vmimage-view.1.md)
: Show one VM image.

## Environment

`AFAKT_VM_ASSETS`
: The folder for images, disks, and the state of workloads. It overrides `storage.assets`.

## Files

The folder for images is the data folder for workloads, which `afakt workload create` uses too. [`afakt.toml(5)`](afakt.toml.5.md) describes `storage.assets`, which sets it on Linux, and [`afakt workload`](afakt-workload.1.md#environment) lists its defaults. On Windows there's no default folder, so set `AFAKT_VM_ASSETS`.

## See also

[afakt(1)](afakt.1.md), [afakt-workload(1)](afakt-workload.1.md), [afakt.toml(5)](afakt.toml.5.md)
