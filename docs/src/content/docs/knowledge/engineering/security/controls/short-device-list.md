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
    text: On macOS the virtual machine has only four disks plus a socket device and a source of random numbers.
    evidence:
      - test: internal/adapter/outbound/vmprovider/boottest/vz_darwin_test.go#TestTrial
        shows: real-guest
  - id: serial-port-only
    text: On Linux the only extra device is a serial port for output.
    evidence: []
---

# Short device list (C2)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| [G1](../guarantees/no-private-networks.md) | [R2](../threats/virtual-machine-process-takeover.md) | In part |

## How it works

The macOS guest has no console. Linux adds a serial port for guest output only, since the launcher doesn't receive standard input. Guest text goes to a console file capped at 1 MiB. On failure, the driver quotes text from that file in the hypervisor log. Cloud Hypervisor enables the serial port with `--serial tty` and disables its separate console device with `--console off`.

Guests have no shared folder or display. With no network interface on either system, it reaches other computers through [the supervisor](one-kind-of-guest-request.md).

Each device is code on the host that reads what the guest sends. A short list leaves less to attack.

## Requirements

| What must be true | Tests |
| --- | --- |
| On macOS the virtual machine has only four disks plus a socket device and a source of random numbers. | `TestTrial` |
| On Linux the only extra device is a serial port for output. | None |

## Limits

- The guest can still interact with all six attached devices. `TestTrial` checks the devices listed in `/sys/bus/virtio/devices`. Platform devices outside that bus are beyond the test's scope.

## Source files

`configuration`, `attachDevices` and `storage` in [`configuration.go`](../../../../../../../../internal/driver/macos/vz/configuration.go) describe the macOS devices. `storage` in [`serve.go`](../../../../../../../../internal/adapter/outbound/vmprovider/serve.go) lists the four disks. `hypervisorArgs` in [`folder_linux.go`](../../../../../../../../internal/driver/linux/cloudhypervisor/folder_linux.go) sets the Linux devices. `launch` in [`driver_linux.go`](../../../../../../../../internal/driver/linux/cloudhypervisor/driver_linux.go) leaves the launcher's standard input unset and limits its output file to `consoleLimit`.
