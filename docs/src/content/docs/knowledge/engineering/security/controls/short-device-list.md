---
type: Security Control
title: "Short device list (C2)"
sidebar:
  order: 2
description: "The virtual machine has four disks, a socket device and a source of random numbers. It has no other devices."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-23"
x-afakt-id: 01mafc4gsjfmsavzp2ssb61qrj
x-afakt-label: C2
x-afakt-tested: real-guest
x-afakt-relations:
  satisfies:
    - ../guarantees/no-network.md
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
    evidence:
      - test: internal/bootstrap/worker/boottest/vz_darwin_test.go#TestTrial
        shows: real-guest
---

# Short device list (C2)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| [G1](../guarantees/no-network.md) | [R2](../threats/virtual-machine-process-takeover.md) | Yes, real guest |

## How it works

The virtual machine has four disks, a socket device, and a source of random numbers. It has no network interface, shared folder, console, or display.

Each device is code on the Mac that reads what the guest sends. A short list leaves less to attack.

## Requirements

| What must be true | Tests |
| --- | --- |
| The virtual machine has four disks, a socket device and a source of random numbers, and no other device. | `TestTrial` |

## Limits

- The guest can still interact with all six attached devices. `TestTrial` checks the devices listed in `/sys/bus/virtio/devices`. Platform devices outside that bus are beyond the test's scope.

## Source files

`configuration`, `attachDevices` and `storage` in [`configuration.go`](../../../../../../../../internal/adapter/outbound/vz/configuration.go) describe the devices. `storage` in [`vz_darwin.go`](../../../../../../../../internal/adapter/outbound/vmprovider/vz_darwin.go) lists the four disks.
