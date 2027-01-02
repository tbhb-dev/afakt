---
type: Security Control
title: "Fixed size for each virtual machine (C11)"
sidebar:
  order: 11
description: "The processors, memory and disk space that one workload can use."
tags: [afakt, security, controls]
status: draft
updated: "2027-01-02"
x-afakt-id: 01mafc4gsmfhfbvgxd6kf04j53
x-afakt-label: C11
x-afakt-tested: partial
x-afakt-relations:
  mitigates:
    - ../threats/host-exhaustion.md
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/serve.go
    names: [machine, defaultMemory]
  - file: internal/adapter/outbound/vmprovider/disks.go
    names: [growDisk]
  - file: internal/domain/workload/disks.go
    names: [scratchSize, workspaceSize, MaxDiskSize]
  - file: internal/modules/workloads/disk.go
    names: [homeSize]
x-afakt-values:
  - text: 4 processors
    file: internal/adapter/outbound/vmprovider/serve.go
    code: "resources.VCPUs = 4"
  - text: 6 GiB
    file: internal/adapter/outbound/vmprovider/serve.go
    code: "defaultMemory = 6 << 30"
  - text: 32 GiB
    file: internal/domain/workload/disks.go
    code: "workspaceSize = 32 << 30"
  - text: 16 GiB
    file: internal/modules/workloads/disk.go
    code: "homeSize = 16 << 30"
  - text: 64 GiB
    file: internal/domain/workload/disks.go
    code: "scratchSize = 64 << 30"
  - text: 1 TiB
    file: internal/domain/workload/disks.go
    code: "MaxDiskSize = 1 << 40"
x-afakt-requirements:
  - id: processors-and-memory
    text: Each virtual machine gets 4 processors and 6 GiB of memory.
    evidence: []
  - id: disk-size
    text: The workspace disk defaults to 32 GiB, and the scratch disk defaults to 64 GiB. The home disk defaults to 16 GiB. Each has a limit of 1 TiB.
    evidence:
      - test: internal/adapter/outbound/vmprovider/serve_test.go#TestStorageSizes
        shows: stand-in
      - test: internal/adapter/outbound/vmprovider/serve_test.go#TestGrowthLimits
        shows: stand-in
---

# Fixed size for each virtual machine (C11)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| None | [R6](../threats/host-exhaustion.md) | In part |

## How it works

The guest can write to its scratch and workspace disks. The new supervisor also attaches a writable home disk.

## Requirements

| What must be true | Tests |
| --- | --- |
| Each virtual machine gets 4 processors and 6 GiB of memory. | None |
| The workspace disk defaults to 32 GiB, and the scratch disk defaults to 64 GiB. The home disk defaults to 16 GiB. Each has a limit of 1 TiB. | `TestStorageSizes`, `TestGrowthLimits` |

## Limits

- afakt doesn't limit the number of workloads or how long they run.
- On Linux, nothing limits the memory of the hypervisor's own process. A guest that took it over can use more than its size.

## Source files

`machine` in [`serve.go`](../../../../../../../../internal/adapter/outbound/vmprovider/serve.go), `workspaceSize` and `scratchSize` in [`disks.go`](../../../../../../../../internal/domain/workload/disks.go), and `homeSize` in [`disk.go`](../../../../../../../../internal/modules/workloads/disk.go). `TestStorageSizes` in [`serve_test.go`](../../../../../../../../internal/adapter/outbound/vmprovider/serve_test.go) checks the copies that each workload gets.
