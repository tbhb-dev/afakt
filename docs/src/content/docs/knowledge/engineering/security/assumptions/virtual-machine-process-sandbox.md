---
type: Security Assumption
title: "Virtual machine process sandbox (A5)"
sidebar:
  order: 5
description: "The virtual machine process stays in its sandbox."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-26"
x-afakt-id: 01mafc4gswf4gaerssd1e0qbj7
x-afakt-label: A5
x-afakt-relations:
  relied-on-by:
    - ../boundaries/guest-to-virtual-machine-process.md
---

# Virtual machine process sandbox (A5)

The virtual machine process stays in its sandbox. [TB1](../boundaries/guest-to-virtual-machine-process.md) relies on it.

## If it's wrong

A guest that takes over that process gets more of the computer than the sandbox allows.

- **On a Mac,** the sandbox is Apple's. A manual check on macOS 27.2 called `sandbox_check` on two running processes and found both sandboxed. No test repeats it, and afakt doesn't check at launch.
- **On Linux,** afakt sets up the sandbox, and `TestHostileHypervisor` attacks it from inside. The sandbox relies on the Linux kernel. afakt's filter lists the kernel calls that it refuses, and allows the others. The process also needs `/dev/kvm`. A bug in the kernel behind one of these can still lead out.
