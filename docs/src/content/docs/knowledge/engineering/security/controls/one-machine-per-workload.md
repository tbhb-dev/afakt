---
type: Security Control
title: "One virtual machine for each workload (C1)"
sidebar:
  order: 1
description: "Each workload has its own virtual machine, in its own process that runs in a sandbox."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-28"
x-afakt-id: 01mafc4gsjfmt9vc3qhepxkfty
x-afakt-label: C1
x-afakt-tested: partial
x-afakt-relations:
  satisfies:
    - ../guarantees/no-changes-to-other-workloads.md
  mitigates:
    - ../threats/virtual-machine-process-takeover.md
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/serve.go
    names: [Serve, run]
  - file: internal/driver/macos/vz/driver.go
    names: [Start]
  - file: internal/driver/linux/vmsandbox/launcher.go
    names: [LaunchHypervisor, CheckHost, BubblewrapArgs]
  - file: internal/driver/linux/vmsandbox/confine.go
    names: [confine, mountRules, deviceRules]
  - file: internal/driver/linux/vmsandbox/seccomp.go
    names: [seccompFilter]
x-afakt-requirements:
  - id: own-machine
    text: Each workload has its own virtual machine.
    evidence: []
  - id: sandboxed-process
    text: On a Mac, macOS runs each virtual machine in a sandboxed process.
    evidence: []
  - id: linux-sandbox
    text: On Linux, a hypervisor that a guest took over can't use the network, start another program, or get to another workload's files and sockets.
    evidence:
      - test: internal/driver/linux/vmsandbox/hostile/confinement_test.go#TestHostileHypervisor
        shows: stand-in
      - test: internal/driver/linux/vmsandbox/seccomp_test.go#TestSeccompPolicy
        shows: stand-in
  - id: no-start-without-sandbox
    text: On Linux, a virtual machine doesn't start if the computer can't provide the sandbox.
    evidence:
      - test: internal/driver/linux/cloudhypervisor/driver_linux_test.go#TestMissingFromHost
        shows: stand-in
      - test: internal/driver/linux/vmsandbox/launcher_test.go#TestUserNamespaceRefused
        shows: stand-in
      - test: internal/driver/linux/vmsandbox/launcher_test.go#TestUntrustedBubblewrap
        shows: stand-in
      - test: internal/driver/linux/vmsandbox/launcher_test.go#TestMinimumLandlockABI
        shows: stand-in
---

# One virtual machine for each workload (C1)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| [G4](../guarantees/no-changes-to-other-workloads.md) | [R2](../threats/virtual-machine-process-takeover.md) | In part |

## How it works

Each workload has its own supervisor, and each supervisor creates one virtual machine. A guest that takes over the process of its virtual machine still has a sandbox around it.

**On a Mac,** Apple's framework runs the machine in a separate process, which macOS sandboxes.

**On Linux,** the machine runs in a Cloud Hypervisor process, and afakt puts these layers around it:

- **Bubblewrap** gives the process namespaces of its own, so it doesn't have a network. From the host's files, it gets the workload's own disks and sockets, plus `/dev/kvm`. The guest's kernel and the images are there too, read-only. It doesn't have capabilities or the user's environment variables.
- **Landlock** limits what the process can do with those files. It can't start any program but Cloud Hypervisor, and can't add or remove a disk.
- **A `seccomp` filter** refuses internet sockets, `io_uring`, tracing, new links, new namespaces, and signals to other processes.
- **Cloud Hypervisor** adds a Landlock layer of its own.

afakt runs only the Bubblewrap at `/usr/bin/bwrap`, and only if nobody but root can change it. If a layer is missing, the virtual machine doesn't start.

## Requirements

| What must be true | Tests |
| --- | --- |
| Each workload has its own virtual machine. | None |
| On a Mac, macOS runs each virtual machine in a sandboxed process. | None |
| On Linux, a hypervisor that a guest took over can't use the network, start another program, or get to another workload's files and sockets. | `TestHostileHypervisor`, `TestSeccompPolicy` |
| On Linux, a virtual machine doesn't start if the computer can't provide the sandbox. | `TestMissingFromHost`, `TestUserNamespaceRefused`, `TestUntrustedBubblewrap`, `TestMinimumLandlockABI` |

## Limits

- On a Mac, Apple defines the sandbox and doesn't document it. afakt doesn't add confinement of its own.
- On a Mac, afakt doesn't check for the sandbox at launch. A manual check on macOS 27.2 called `sandbox_check` on two running processes and found both sandboxed. No test repeats it.
- On Linux, afakt's filter lists the kernel calls that it refuses, and allows the others. afakt doesn't test the filters that Cloud Hypervisor adds itself.
- On Linux, a process in the sandbox can use any amount of memory and processor time. afakt doesn't limit its disk space or disk traffic either, or the number of copies that it starts of itself.

## Source files

`Serve` and `run` in [`serve.go`](../../../../../../../../internal/adapter/outbound/vmprovider/serve.go), and `Start` in [`driver.go`](../../../../../../../../internal/driver/macos/vz/driver.go), start the virtual machine on a Mac.

On Linux, `LaunchHypervisor`, `CheckHost`, and `BubblewrapArgs` in [`launcher.go`](../../../../../../../../internal/driver/linux/vmsandbox/launcher.go) check the computer and set up Bubblewrap. `confine` in [`confine.go`](../../../../../../../../internal/driver/linux/vmsandbox/confine.go) applies Landlock with the rules of `mountRules` and `deviceRules`, and then `seccompFilter` in [`seccomp.go`](../../../../../../../../internal/driver/linux/vmsandbox/seccomp.go). `TestHostileHypervisor` in [`confinement_test.go`](../../../../../../../../internal/driver/linux/vmsandbox/hostile/confinement_test.go) runs a hostile program in place of the hypervisor. The attacks work without the sandbox. In it, they have to fail. `TestSeccompPolicy` in [`seccomp_test.go`](../../../../../../../../internal/driver/linux/vmsandbox/seccomp_test.go) checks the filter.
