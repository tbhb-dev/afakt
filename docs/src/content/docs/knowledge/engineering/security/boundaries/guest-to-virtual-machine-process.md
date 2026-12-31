---
type: Trust Boundary
title: "Guest to the virtual machine process (TB1)"
sidebar:
  order: 1
description: "Requests to the disks and the socket device, and to a source of random numbers. On Linux, also what the guest writes to its serial port."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-30"
x-afakt-id: 01mafc4gsqe3crj6v1bceecnwd
x-afakt-label: TB1
x-afakt-relations:
  goes-from:
    - ../zones/guest.md
  goes-to:
    - ../zones/virtual-machine-process.md
  protected-by:
    - ../controls/one-machine-per-workload.md
    - ../controls/short-device-list.md
---

# Guest to the virtual machine process (TB1)

From [Z1](../zones/guest.md) to [Z2](../zones/virtual-machine-process.md).

## Attack surface

| Entry point | Data |
| --- | --- |
| Disks | Requests of the guest |
| Socket device | Requests of the guest |
| Source of random numbers | Requests of the guest |
| Serial port, on Linux | What the guest writes to it |

## What protects it

The hypervisor and the process's sandbox ([C1](../controls/one-machine-per-workload.md)), and a short device list ([C2](../controls/short-device-list.md)).
