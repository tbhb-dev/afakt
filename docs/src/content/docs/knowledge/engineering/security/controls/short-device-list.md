---
type: Security Control
title: "Short device list (C2)"
sidebar:
  order: 2
description: "The virtual machine has four disks and two other devices for sockets and random numbers. Linux adds a serial port for output only."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-28"
x-afakt-id: 01mafc4gsjfmsavzp2ssb61qrj
x-afakt-label: C2
x-afakt-tested: automated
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
    evidence:
      - test: internal/adapter/outbound/vmprovider/boottest/vz_darwin_test.go#TestTrial
        shows: real-guest
  - id: linux-devices
    text: On Linux, afakt asks Cloud Hypervisor for only disks, a socket device, and a serial port.
    evidence:
      - test: internal/driver/linux/cloudhypervisor/folder_linux_test.go#TestHypervisorArgs
        shows: stand-in
---

# Short device list (C2)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| [G1](../guarantees/no-private-networks.md) | [R2](../threats/virtual-machine-process-takeover.md) | Yes |

## How it works

A guest on a Mac has no console. Linux gives it a serial port that only takes its output, since the launcher doesn't receive standard input. That text goes to a console file in the workload's folder, capped at 1 MiB. If the hypervisor fails, the supervisor's log quotes the end of that file. Cloud Hypervisor enables the serial port with `--serial tty` and disables its separate console device with `--console off`.

The guest has no shared folder, display, or network interface on either system. It reaches other computers through [the supervisor](one-kind-of-guest-request.md).

Each device is code on the host that reads what the guest sends. A short list leaves less to attack.

## Requirements

| What must be true | Tests |
| --- | --- |
| On a Mac, the virtual machine has only four disks, a socket device, and a source of random numbers. | `TestTrial` |
| On Linux, afakt asks Cloud Hypervisor for only disks, a socket device, and a serial port. | `TestHypervisorArgs` |

## Limits

- On Linux, the guest also has a source of random numbers. Cloud Hypervisor always adds it, so it isn't in the list of what afakt asks for. No test looks at the devices of a real guest on Linux.
- The guest can still interact with each attached device. On a Mac, `TestTrial` checks the devices listed in `/sys/bus/virtio/devices`. Platform devices outside that bus are beyond the test's scope.
- The list leaves out what the hypervisor builds in, such as a clock.

## Source files

`configuration`, `attachDevices` and `storage` in [`configuration.go`](../../../../../../../../internal/driver/macos/vz/configuration.go) describe the macOS devices. `storage` in [`serve.go`](../../../../../../../../internal/adapter/outbound/vmprovider/serve.go) lists the four disks. `hypervisorArgs` in [`folder_linux.go`](../../../../../../../../internal/driver/linux/cloudhypervisor/folder_linux.go) sets the Linux devices. `launch` in [`driver_linux.go`](../../../../../../../../internal/driver/linux/cloudhypervisor/driver_linux.go) leaves the launcher's standard input unset and limits its output file to `consoleLimit`. `TestHypervisorArgs` in [`folder_linux_test.go`](../../../../../../../../internal/driver/linux/cloudhypervisor/folder_linux_test.go) compares the whole list of options.
