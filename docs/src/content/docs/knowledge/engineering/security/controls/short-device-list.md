---
type: Security Control
title: "Short device list (C2)"
sidebar:
  order: 2
description: "The virtual machine has four disks and two other devices for sockets and random numbers. Linux adds only a serial port."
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
    text: On macOS the virtual machine has only four disks plus a socket device and a source of random numbers. Linux adds only a serial port.
    evidence: []
---

# Short device list (C2)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| [G1](../guarantees/no-private-networks.md) | [R2](../threats/virtual-machine-process-takeover.md) | No |

## How it works

The macOS guest has no console. Linux adds a serial port for the guest console. The driver quotes its output in the hypervisor failure log. Cloud Hypervisor enables the serial port with `--serial tty` and disables its separate console device with `--console off`.

Guests have no shared folder or display. With no network interface on either system, it reaches other computers through [the supervisor](one-kind-of-guest-request.md).

Each device is code on the host that reads what the guest sends. A short list leaves less to attack.

## Requirements

| What must be true | Tests |
| --- | --- |
| On macOS the virtual machine has only four disks plus a socket device and a source of random numbers. Linux adds only a serial port. | None |

## Limits

- CI doesn't check the device list. `TestTrial` reads it from a real guest, but expects three disks. CI doesn't run that test.

## Source files

`configuration`, `attachDevices` and `storage` in [`configuration.go`](../../../../../../../../internal/driver/macos/vz/configuration.go) describe the macOS devices. `storage` in [`serve.go`](../../../../../../../../internal/adapter/outbound/vmprovider/serve.go) lists the four disks. `hypervisorArgs` in [`folder_linux.go`](../../../../../../../../internal/driver/linux/cloudhypervisor/folder_linux.go) sets the Linux devices.
