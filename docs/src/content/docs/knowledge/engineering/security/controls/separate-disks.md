---
type: Security Control
title: "Separate disks for each guest (C3)"
sidebar:
  order: 3
description: "Disks that a guest writes stay with that guest, because the host doesn't mount or share them."
tags: [afakt, security, controls]
status: draft
updated: "2027-01-02"
x-afakt-id: 01mafc4gsjex5scmvjdhhgqmnr
x-afakt-label: C3
x-afakt-tested: partial
x-afakt-relations:
  satisfies:
    - ../guarantees/guest-disks-not-mounted.md
    - ../guarantees/no-changes-to-other-workloads.md
  mitigates:
    - ../threats/virtual-machine-process-takeover.md
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/serve.go
    names: [storage, clone]
  - file: internal/driver/macos/vz/configuration.go
    names: [storage]
  - file: internal/driver/linux/cloudhypervisor/folder_linux.go
    names: [hypervisorArgs, link]
x-afakt-requirements:
  - id: read-only-system-disk
    text: A guest can't write to the system disk.
    evidence:
      - test: internal/bootstrap/localworkload/localworkload_test.go#TestLocalControlKey
        shows: real-guest
      - test: internal/driver/linux/cloudhypervisor/folder_linux_test.go#TestHypervisorArgs
        shows: stand-in
  - id: read-only-image-disk
    text: A guest can't write to the image disk.
    evidence: []
  - id: own-copies
    text: Each workload gets its own scratch disk and workspace disk. The new supervisor also gives it a home disk.
    evidence: []
  - id: removed-on-delete
    text: Deleting a workload removes its disks.
    evidence:
      - test: internal/bootstrap/localworkload/localworkload_test.go#TestLocalControlKey
        shows: real-guest
      - test: internal/adapter/outbound/vmprovider/local/host_test.go#TestLostWorkload
        shows: stand-in
      - test: internal/adapter/outbound/vmprovider/lost_test.go#TestDiscard
        shows: stand-in
  - id: not-mounted
    text: The host doesn't mount a disk that a guest can write.
    evidence: []
---

# Separate disks for each guest (C3)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| [G3](../guarantees/guest-disks-not-mounted.md), [G4](../guarantees/no-changes-to-other-workloads.md) | [R2](../threats/virtual-machine-process-takeover.md) | In part |

## How it works

- **The system disk and the image disk are read-only.** Each workload has its own copy of the system disk. Workloads with the same image share one image disk, and no guest can change it for another. The guest's own startup script stops the boot if the system disk is writable. It doesn't check the image disk.
- **Changes to the image's files go to the scratch disk.** The guest puts a writable layer there, over the image disk.
- **The scratch and workspace disks are copies.** The new supervisor also makes a copy of the home disk for the workload. Deleting the workload deletes its copies.
- **The host never mounts them.** File system code on the computer doesn't read what a guest wrote.

## Requirements

| What must be true | Tests |
| --- | --- |
| A guest can't write to the system disk. | `TestLocalControlKey`, `TestHypervisorArgs` |
| A guest can't write to the image disk. | None |
| Each workload gets its own scratch disk and workspace disk. The new supervisor also gives it a home disk. | None |
| Deleting a workload removes its disks. | `TestLocalControlKey`, `TestLostWorkload`, `TestDiscard` |
| The host doesn't mount a disk that a guest can write. | None |

## Limits

- afakt doesn't encrypt the disks.
- After a crash, the disks stay until the user runs `delete`. If `run --rm` made the workload, that command deletes them while it still waits, and otherwise the next `run` does. `exec` and `shell` refuse to use that workload.

## Source files

`storage` and `clone` in [`serve.go`](../../../../../../../../internal/adapter/outbound/vmprovider/serve.go), and `storage` in [`configuration.go`](../../../../../../../../internal/driver/macos/vz/configuration.go), which attaches each disk on a Mac. On Linux, `link` and `hypervisorArgs` in [`folder_linux.go`](../../../../../../../../internal/driver/linux/cloudhypervisor/folder_linux.go) do that. They put the read-only disks into a folder that the sandbox mounts read-only. `TestHypervisorArgs` in [`folder_linux_test.go`](../../../../../../../../internal/driver/linux/cloudhypervisor/folder_linux_test.go) checks the read-only option. `TestLocalControlKey` in [`localworkload_test.go`](../../../../../../../../internal/bootstrap/localworkload/localworkload_test.go) boots a guest, which needs a read-only system disk, and checks that a delete leaves nothing in the state folder. Without a guest, `TestLostWorkload` in [`host_test.go`](../../../../../../../../internal/adapter/outbound/vmprovider/local/host_test.go) deletes a workload whose supervisor is gone, and `TestDiscard` in [`lost_test.go`](../../../../../../../../internal/adapter/outbound/vmprovider/lost_test.go) does so for one that has a disk.
