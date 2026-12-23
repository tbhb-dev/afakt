---
type: Threat
title: "Virtual machine process taken over by a guest (R2)"
sidebar:
  order: 2
description: "A guest escapes into the Apple process that runs its virtual machine."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-23"
x-afakt-id: 01mafc4gsme0cswnztxxsp1dxr
x-afakt-label: R2
x-afakt-threat-severity: high
x-afakt-threat-likelihood: unlikely
x-afakt-threat-risk: medium
x-afakt-layers: [L4]
x-afakt-asi: [T11, T31]
x-afakt-relations:
  carried-out-by:
    - ../actors/hostile-guest-code.md
    - ../actors/image-publisher.md
---

# Virtual machine process taken over by a guest (R2)

| Severity | Likelihood | Risk | Layers | Taxonomy | Actors |
| --- | --- | --- | --- | --- | --- |
| High | `Unlikely` | Medium | L4 | T11, T31 | [TA1](../actors/hostile-guest-code.md), [TA2](../actors/image-publisher.md) |

## Attack

Guest root exploits the hypervisor or one of the emulated devices, and runs code in Apple's virtual machine process.

## Controls

- macOS runs that process in a sandbox, and each workload has its own ([C1](../controls/one-machine-per-workload.md)).
- A short device list leaves less to attack ([C2](../controls/short-device-list.md)).
- The process gets the disks of its own workload, and the system disk and image disk are read-only ([C3](../controls/separate-disks.md)).

## Residual

Apple defines the sandbox and doesn't document it. afakt doesn't add confinement of its own. No test attacks the process from inside.
