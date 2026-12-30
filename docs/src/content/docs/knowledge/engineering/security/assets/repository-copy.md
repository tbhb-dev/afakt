---
type: Asset
title: "Copy of a repository (AF12)"
sidebar:
  order: 12
description: "A commit and its history that the user has copied into a workload."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-29"
x-afakt-id: 01mapsahj9fer871w5nbmjh60d
x-afakt-label: AF12
x-afakt-asset-class: confidential
x-afakt-relations:
  crosses:
    - ../boundaries/guest-to-supervisor.md
    - ../boundaries/supervisor-to-server.md
  protected-by:
    - ../controls/only-the-checked-out-commit.md
    - ../controls/separate-disks.md
---

# Copy of a repository (AF12)

The commit that `create --repo` copies into a workload, or that an agent run starts from, with its history. That's the files, messages, and authors of it and of each earlier commit.

| Class | Crosses |
| --- | --- |
| Confidential | [TB2](../boundaries/guest-to-supervisor.md), [TB6](../boundaries/supervisor-to-server.md) |

## Location

On the computer, `afakt` builds the copy in a private temporary folder and deletes that folder before the virtual machine starts. After that, the copy is in an open file without a name, until `create` ends. Agent runs differ. The server builds their copy when a worker requests it, and the worker then keeps its download in another open file without a name until the run ends.

In the guest, the files are on the workspace disk. The copied file `.git/copy.bundle` is there too while the guest unpacks it.

## When it's destroyed

With the workload. If the copy fails, `create` deletes the workload. After a `kill -9` of `create`, the temporary folder or the workload can still exist.

## Controls

The copy contains only the chosen commit and its history ([C18](../controls/only-the-checked-out-commit.md)). Once they're in the guest, they're on a disk that the host doesn't mount ([C3](../controls/separate-disks.md)).
