---
type: Security Control
title: "One virtual machine for each workload (C1)"
sidebar:
  order: 1
description: "Each workload has its own virtual machine, in its own Apple process that macOS sandboxes."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-22"
x-afakt-id: 01mafc4gsjfmt9vc3qhepxkfty
x-afakt-label: C1
x-afakt-tested: none
x-afakt-relations:
  satisfies:
    - ../guarantees/no-changes-to-other-workloads.md
  mitigates:
    - ../threats/virtual-machine-process-takeover.md
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/vz_darwin.go
    names: [Serve, run]
  - file: internal/adapter/outbound/vz/driver.go
    names: [Start]
x-afakt-requirements:
  - id: own-machine
    text: Each workload has its own virtual machine.
    evidence: []
  - id: sandboxed-process
    text: macOS runs each virtual machine in a sandboxed process.
    evidence: []
---

# One virtual machine for each workload (C1)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| [G4](../guarantees/no-changes-to-other-workloads.md) | [R2](../threats/virtual-machine-process-takeover.md) | No |

## How it works

Each workload has its own supervisor, and each supervisor creates one virtual machine. Apple's framework runs that machine in a separate process, which macOS sandboxes. A guest that takes over that process still has the sandbox around it.

## Requirements

| What must be true | Tests |
| --- | --- |
| Each workload has its own virtual machine. | None |
| macOS runs each virtual machine in a sandboxed process. | None |

## Limits

- Apple defines the sandbox and doesn't document it. afakt doesn't add confinement of its own.
- afakt doesn't check for the sandbox at launch. A manual check on macOS 27.2 called `sandbox_check` on two running processes and found both sandboxed. No test repeats it.

## Source files

`Serve` and `run` in [`vz_darwin.go`](../../../../../../../../internal/adapter/outbound/vmprovider/vz_darwin.go), and `Start` in [`driver.go`](../../../../../../../../internal/adapter/outbound/vz/driver.go). No test checks this control.
