---
type: Security Control
title: "Short device list (C2)"
sidebar:
  order: 2
description: "The virtual machine has four disks, a socket device and a source of random numbers. It has no other devices."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-25"
x-afakt-id: 01mafc4gsjfmsavzp2ssb61qrj
x-afakt-label: C2
x-afakt-tested: none
x-afakt-relations:
  satisfies:
    - ../guarantees/no-private-networks.md
  mitigates:
    - ../threats/virtual-machine-process-takeover.md
x-afakt-code:
  - file: internal/adapter/outbound/vz/configuration.go
    names: [configuration, attachDevices, storage]
  - file: internal/adapter/outbound/vmprovider/vz_darwin.go
    names: [storage]
x-afakt-requirements:
  - id: no-other-device
    text: The virtual machine has four disks, a socket device and a source of random numbers, and no other device.
    evidence: []
---

# Short device list (C2)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| [G1](../guarantees/no-private-networks.md) | [R2](../threats/virtual-machine-process-takeover.md) | No |

## How it works

The virtual machine has four disks, a socket device, and a source of random numbers. It has no network interface, shared folder, console, or display. That leaves [the supervisor](one-kind-of-guest-request.md) as the way to other computers.

Each device is code on the Mac that reads what the guest sends. A short list leaves less to attack.

## Requirements

| What must be true | Tests |
| --- | --- |
| The virtual machine has four disks, a socket device and a source of random numbers, and no other device. | None |

## Limits

- CI doesn't check the device list. `TestTrial` reads it from a real guest, but expects three disks. CI doesn't run that test.

## Source files

`configuration`, `attachDevices` and `storage` in [`configuration.go`](../../../../../../../../internal/adapter/outbound/vz/configuration.go) describe the devices. `storage` in [`vz_darwin.go`](../../../../../../../../internal/adapter/outbound/vmprovider/vz_darwin.go) lists the four disks.
