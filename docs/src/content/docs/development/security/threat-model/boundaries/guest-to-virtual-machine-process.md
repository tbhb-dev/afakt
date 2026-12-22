---
type: Trust Boundary
title: "Guest to Apple's virtual machine process (TB1)"
sidebar:
  order: 1
description: "Requests to the disks and the socket device, and to a source of random numbers."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-22"
x-afakt-id: 01mafc4gsqe3crj6v1bceecnwd
x-afakt-label: TB1
x-afakt-relations:
  from:
    - ../zones/guest.md
  to:
    - ../zones/virtual-machine-process.md
  protected_by:
    - ../../controls/one-machine-per-workload.md
    - ../../controls/short-device-list.md
---

# Guest to Apple's virtual machine process (TB1)

From [Z1](../zones/guest.md) to [Z2](../zones/virtual-machine-process.md).

## What crosses

Requests to the disks and the socket device, and to a source of random numbers.

## What protects it

The hypervisor and the process's sandbox ([C1](../../controls/one-machine-per-workload.md)), and a short device list ([C2](../../controls/short-device-list.md)).
