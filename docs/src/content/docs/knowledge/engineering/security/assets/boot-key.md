---
type: Asset
title: "Key of a boot (AF7)"
sidebar:
  order: 7
description: "The key that a guest signs in with, once for each boot."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-31"
x-afakt-id: 01mand2t4zerktewxevaww1dge
x-afakt-label: AF7
x-afakt-asset-class: confidential
x-afakt-relations:
  crosses:
    - ../boundaries/guest-to-supervisor.md
  protected-by:
    - ../controls/one-connection-per-boot.md
---

# Key of a boot (AF7)

The private key that the guest shows its certificate with when it signs in to its supervisor. It works only for its own boot, and only until the guest has signed in.

Only the present programs have this key. In the new ones, `afakt-next` and the programs that go with it, the guest doesn't have a key or show a certificate. It [checks its host](../controls/one-connection-per-boot.md) instead, so this asset goes when they replace the present ones.

| Class | Crosses |
| --- | --- |
| Confidential | [TB2](../boundaries/guest-to-supervisor.md) |

## Location

On the computer, the file `initrd.signed` in the workload's folder `boot`, until the sign-in. In the guest, a folder in memory that only root can open, and then the memory of the guest's program. After a save, `TestBootKey` in [`boot_test.go`](../../../../../../../../internal/adapter/outbound/vz/boottest/boot_test.go) searches the guest's two writable disks for the whole key, as text and as binary data, and doesn't find it.

## When it's destroyed

The supervisor empties and deletes the file when the guest signs in, or when the boot fails. The guest deletes its copy as soon as it has read it. After a crash of the supervisor, the file stays until the next command for the workload, such as `list` or `delete`. None of this erases the data from the computer's storage.

In the design, [saved memory](../../architecture/workloads/instances.md#idle-conversations) is the exception. Because the new supervisor needs the key after a resume, it then goes into the encrypted file with the memory. That file has one use, and the worker deletes it afterward.

## Controls

The file has mode `0600`, and its folder is private to the user. The supervisor takes only one session for each boot ([C5](../controls/one-connection-per-boot.md)).
