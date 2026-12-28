---
type: Threat
title: "Computer exhausted by workloads (R6)"
sidebar:
  order: 6
description: "Workloads use up the processors, memory or disk space of the computer."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-28"
x-afakt-id: 01mafc4gsnexyrw3m91cddywp7
x-afakt-label: R6
x-afakt-threat-severity: low
x-afakt-threat-likelihood: likely
x-afakt-threat-risk: medium
x-afakt-layers: [L4]
x-afakt-asi: [T4]
x-afakt-relations:
  carried-out-by:
    - ../actors/hostile-guest-code.md
    - ../actors/runaway-program.md
x-afakt-values:
  - text: 50 GB
    file: internal/adapter/outbound/imagecache/cache.go
    code: "Limit = 50_000_000_000"
  - text: 96 GiB
    file: internal/adapter/outbound/vmprovider/serve.go
    code: "plan.storage(ctx, scratchSize, workspaceSize)"
  - text: 64 GiB
    file: internal/adapter/outbound/vmprovider/disks.go
    code: "scratchSize = 64 << 30"
  - text: 32 GiB
    file: internal/adapter/outbound/vmprovider/disks.go
    code: "workspaceSize = 32 << 30"
---

# Computer exhausted by workloads (R6)

| Severity | Likelihood | Risk | Layers | Taxonomy | Actors |
| --- | --- | --- | --- | --- | --- |
| Low | `Likely` | Medium | L4 | T4 | [TA1](../actors/hostile-guest-code.md), [TA3](../actors/runaway-program.md) |

## Attack

A program in a guest runs all its processors and fills its memory and disks. It can also use up the internet connection. Or the user forgets workloads, and each one goes on running.

## Controls

Each virtual machine has a fixed size ([C11](../controls/fixed-machine-size.md)). When the image cache is over 50 GB, `create` and `run` delete what no workload used for the longest time.

## Residual

One workload can fill 96 GiB of the computer (64 GiB for scratch and 32 GiB for workspace). afakt checks the free space only at the start, and a full disk also hits the computer's other programs.

afakt doesn't limit the number of workloads, how long they run, or how much they transfer. Without a command, a workload can keep running until the user deletes it or the computer shuts down. The main process's exit triggers shutdown. For `run`, shutdown waits until the supervisor sends the remaining output and exit status or `run` ends. The disks stay until `delete` removes them, and `run --rm` deletes its own workload. Use `list` to see each workload's state.

The image cache can stay over 50 GB because afakt protects a local workload's cached images while its supervisor runs. Once the supervisor ends, a later cleanup can delete those images if no other workload uses them. A download from another `create` or `run` also blocks cleanup.
