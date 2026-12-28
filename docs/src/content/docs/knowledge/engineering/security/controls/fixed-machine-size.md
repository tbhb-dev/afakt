---
type: Security Control
title: "Fixed size for each virtual machine (C11)"
sidebar:
  order: 11
description: "The processors, memory and disk space that one workload can use."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-26"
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
    names: [scratchSize, workspaceSize]
x-afakt-values:
  - text: 4 processors
    file: internal/adapter/outbound/vmprovider/serve.go
    code: "resources.VCPUs = 4"
  - text: 6 GiB
    file: internal/adapter/outbound/vmprovider/serve.go
    code: "defaultMemory = 6 << 30"
  - text: 32 GiB
    file: internal/adapter/outbound/vmprovider/disks.go
    code: "workspaceSize = 32 << 30"
  - text: 64 GiB
    file: internal/adapter/outbound/vmprovider/disks.go
    code: "scratchSize = 64 << 30"
x-afakt-requirements:
  - id: processors-and-memory
    text: Each virtual machine gets 4 processors and 6 GiB of memory.
    evidence: []
  - id: disk-size
    text: The workspace disk has 32 GiB, and the scratch disk has 64 GiB.
    evidence:
      - test: internal/adapter/outbound/vmprovider/serve_test.go#TestStorageSizes
        shows: stand-in
---

# Fixed size for each virtual machine (C11)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| None | [R6](../threats/host-exhaustion.md) | In part |

## How it works

The guest can write to its scratch disk and its workspace disk.

## Requirements

| What must be true | Tests |
| --- | --- |
| Each virtual machine gets 4 processors and 6 GiB of memory. | None |
| The workspace disk has 32 GiB, and the scratch disk has 64 GiB. | `TestStorageSizes` |

## Limits

- afakt doesn't limit the number of workloads or how long they run.
- On Linux, nothing limits the memory of the hypervisor's own process. A guest that took it over can use more than its size.

## Source files

`machine` in [`serve.go`](../../../../../../../../internal/adapter/outbound/vmprovider/serve.go), and `workspaceSize` and `scratchSize` in [`disks.go`](../../../../../../../../internal/adapter/outbound/vmprovider/disks.go). `TestStorageSizes` in [`serve_test.go`](../../../../../../../../internal/adapter/outbound/vmprovider/serve_test.go) checks the copies that each workload gets.
