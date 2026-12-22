---
type: Security Control
title: "Short device list (C2)"
sidebar:
  order: 2
description: "The virtual machine has three disks, a socket device and a source of random numbers. It has no other devices."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-22"
x-afakt-id: 01mafc4gsjfmsavzp2ssb61qrj
x-afakt-label: C2
x-afakt-tested: none
x-afakt-relations:
  satisfies:
    - ../threat-model/guarantees/no-network.md
  mitigates:
    - ../threat-model/threats/virtual-machine-process-takeover.md
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/vz_darwin.go
    names: [attachDevices, storage]
x-afakt-requirements:
  - id: no-other-device
    text: The virtual machine has three disks, a socket device and a source of random numbers, and no other device.
    evidence: []
---

# Short device list (C2)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| [G1](../threat-model/guarantees/no-network.md) | [R2](../threat-model/threats/virtual-machine-process-takeover.md) | No |

## How it works

The virtual machine has three disks, a socket device, and a source of random numbers. It has no network interface, shared folder, console, or display.

Each device is code on the Mac that reads what the guest sends. A short list leaves less to attack.

## Requirements

| What must be true | Tests |
| --- | --- |
| The virtual machine has three disks, a socket device and a source of random numbers, and no other device. | None |

## Limits

- CI doesn't check the device list. `TestTrial` checks it with a real guest, and CI doesn't run that test.

## Source files

`attachDevices` and `storage` in [`vz_darwin.go`](../../../../../../../internal/adapter/outbound/vmprovider/vz_darwin.go).
