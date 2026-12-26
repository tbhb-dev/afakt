---
type: Security Control
title: "Short device list (C2)"
sidebar:
  order: 2
description: "The virtual machine has four disks and two other devices for sockets and random numbers. Linux adds a serial port for output only."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-26"
x-afakt-id: 01mafc4gsjfmsavzp2ssb61qrj
x-afakt-label: C2
x-afakt-tested: partial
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
  - file: internal/driver/linux/cloudhypervisor/driver_linux.go
    names: [launch, consoleLimit]
x-afakt-values:
  - text: 1 MiB
    file: internal/driver/linux/cloudhypervisor/driver_linux.go
    code: "consoleLimit = 1 << 20"
x-afakt-requirements:
  - id: no-other-device
    text: On a Mac, the virtual machine has only four disks, a socket device, and a source of random numbers.
    evidence: []
  - id: linux-devices
    text: On Linux, afakt asks Cloud Hypervisor for only disks, a socket device, and a serial port.
    evidence:
      - test: internal/driver/linux/cloudhypervisor/folder_linux_test.go#TestHypervisorArgs
        shows: stand-in
---

# Short device list (C2)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| [G1](../guarantees/no-private-networks.md) | [R2](../threats/virtual-machine-process-takeover.md) | In part |

## How it works

The macOS guest has no console. Linux adds a serial port for guest output only, since the launcher doesn't receive standard input. That text goes to a console file in the workload's folder, capped at 1 MiB. If the hypervisor fails, the supervisor's log quotes the end of that file. Cloud Hypervisor enables the serial port with `--serial tty` and disables its separate console device with `--console off`.

Guests have no shared folder or display. With no network interface on either system, it reaches other computers through [the supervisor](one-kind-of-guest-request.md).

Each device is code on the host that reads what the guest sends. A short list leaves less to attack.

## Requirements

| What must be true | Tests |
| --- | --- |
| On a Mac, the virtual machine has only four disks, a socket device, and a source of random numbers. | None |
| On Linux, afakt asks Cloud Hypervisor for only disks, a socket device, and a serial port. | `TestHypervisorArgs` |

## Limits

- On a Mac, CI doesn't check the device list. `TestTrial` reads it from a real guest, but expects three disks. CI doesn't run that test.

## Source files

`configuration`, `attachDevices` and `storage` in [`configuration.go`](../../../../../../../../internal/driver/macos/vz/configuration.go) describe the macOS devices. `storage` in [`serve.go`](../../../../../../../../internal/adapter/outbound/vmprovider/serve.go) lists the four disks. `hypervisorArgs` in [`folder_linux.go`](../../../../../../../../internal/driver/linux/cloudhypervisor/folder_linux.go) sets the Linux devices. `launch` in [`driver_linux.go`](../../../../../../../../internal/driver/linux/cloudhypervisor/driver_linux.go) leaves the launcher's standard input unset and limits its output file to `consoleLimit`. `TestHypervisorArgs` in [`folder_linux_test.go`](../../../../../../../../internal/driver/linux/cloudhypervisor/folder_linux_test.go) compares the whole list of options.
