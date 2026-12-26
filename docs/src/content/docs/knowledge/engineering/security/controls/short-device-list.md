---
type: Security Control
title: "Short device list (C2)"
sidebar:
  order: 2
description: "The virtual machine has four disks, a socket device and a source of random numbers. Linux also adds a serial port. It has no other devices."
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
  - file: internal/driver/macos/vz/configuration.go
    names: [configuration, attachDevices, storage]
  - file: internal/adapter/outbound/vmprovider/serve.go
    names: [storage]
  - file: internal/driver/linux/cloudhypervisor/folder_linux.go
    names: [hypervisorArgs]
x-afakt-requirements:
  - id: no-other-device
    text: On macOS the virtual machine has only four disks, a socket device and a source of random numbers. On Linux it also has a serial port and no other devices.
    evidence: []
---

# Short device list (C2)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| [G1](../guarantees/no-private-networks.md) | [R2](../threats/virtual-machine-process-takeover.md) | No |

## How it works

On macOS the virtual machine has four disks, a socket device and a source of random numbers. It has no console. On Linux it also has a serial port that carries guest console text for the hypervisor failure log. Cloud Hypervisor enables the serial port with `--serial tty` and disables its separate console device with `--console off`. Neither system adds a network interface, shared folder or display. That leaves [the supervisor](one-kind-of-guest-request.md) as the way to other computers.

Each device is code on the host that reads what the guest sends. A short list leaves less to attack.

## Requirements

| What must be true | Tests |
| --- | --- |
| On macOS the virtual machine has only four disks, a socket device and a source of random numbers. On Linux it also has a serial port and no other devices. | None |

## Limits

- CI doesn't check the device list. `TestTrial` reads it from a real guest, but expects three disks. CI doesn't run that test.

## Source files

`configuration`, `attachDevices` and `storage` in [`configuration.go`](../../../../../../../../internal/driver/macos/vz/configuration.go) describe the macOS devices. `storage` in [`serve.go`](../../../../../../../../internal/adapter/outbound/vmprovider/serve.go) lists the four disks. `hypervisorArgs` in [`folder_linux.go`](../../../../../../../../internal/driver/linux/cloudhypervisor/folder_linux.go) sets the Linux devices.
