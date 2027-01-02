---
type: Asset
title: "Workload disks (AF3)"
sidebar:
  order: 3
description: "The workspace disk, home disk, and scratch disk of a workload."
tags: [afakt, security, threat-model]
status: draft
updated: "2027-01-02"
x-afakt-id: 01mafc4gsxen9rhpkqghszdwjk
x-afakt-label: AF3
x-afakt-asset-class: internal
x-afakt-relations:
  crosses:
    - ../boundaries/guest-to-virtual-machine-process.md
  protected-by:
    - ../controls/separate-disks.md
---

# Workload disks (AF3)

The workspace disk, home disk, and scratch disk of a workload. A copied repository on them is [an asset of its own](repository-copy.md).

| Class | Crosses |
| --- | --- |
| Internal | [TB1](../boundaries/guest-to-virtual-machine-process.md) |

## Location

The workload's folder, by default under `~/Library/Application Support/dev.afakt/state/` on a Mac and `~/.local/share/afakt/local/` on Linux. afakt doesn't encrypt them.

## When it's destroyed

With the workload. After a crash, they stay until the user runs `delete`. If `run --rm` made the workload, that command deletes them while it still waits, and otherwise the next `run` does.

## Controls

Each workload has its own copies, which the host doesn't mount ([C3](../controls/separate-disks.md)). A program in the workload can [send out](../threats/data-sent-out-by-a-guest.md) the files on them.
