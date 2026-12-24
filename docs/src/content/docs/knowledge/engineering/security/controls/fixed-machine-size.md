---
type: Security Control
title: "Fixed size for each virtual machine (C11)"
sidebar:
  order: 11
description: "The processors, memory and disk space that one workload can use."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-24"
x-afakt-id: 01mafc4gsmfhfbvgxd6kf04j53
x-afakt-label: C11
x-afakt-tested: partial
x-afakt-relations:
  mitigates:
    - ../threats/mac-exhaustion.md
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/vz_darwin.go
    names: [machine, defaultMemory]
  - file: internal/adapter/outbound/vmprovider/disks_darwin.go
    names: [diskSize]
x-afakt-values:
  - text: 4 processors
    file: internal/adapter/outbound/vmprovider/vz_darwin.go
    code: "resources.VCPUs = 4"
  - text: 6 GiB
    file: internal/adapter/outbound/vmprovider/vz_darwin.go
    code: "defaultMemory = 6 << 30"
  - text: 2 GiB
    file: internal/adapter/outbound/vmprovider/disks_darwin.go
    code: "diskSize = 2 << 30"
x-afakt-requirements:
  - id: processors-and-memory
    text: Each virtual machine gets 4 processors and 6 GiB of memory.
    evidence: []
  - id: disk-size
    text: Each disk that a guest can write has 2 GiB.
    evidence:
      - test: internal/adapter/outbound/vmprovider/disks_darwin_test.go#TestPrepareDisksTogether
        shows: stand-in
---

# Fixed size for each virtual machine (C11)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| None | [R6](../threats/mac-exhaustion.md) | In part |

## How it works

The guest can write to its scratch disk and its workspace disk.

## Requirements

| What must be true | Tests |
| --- | --- |
| Each virtual machine gets 4 processors and 6 GiB of memory. | None |
| Each disk that a guest can write has 2 GiB. | `TestPrepareDisksTogether` |

## Limits

- afakt doesn't limit the number of workloads or how long they run.

## Source files

`machine` in [`vz_darwin.go`](../../../../../../../../internal/adapter/outbound/vmprovider/vz_darwin.go), and `diskSize` in [`disks_darwin.go`](../../../../../../../../internal/adapter/outbound/vmprovider/disks_darwin.go). `TestPrepareDisksTogether` in [`disks_darwin_test.go`](../../../../../../../../internal/adapter/outbound/vmprovider/disks_darwin_test.go) checks the size of the two empty disks that afakt prepares once. No test checks the copies that each workload gets.
