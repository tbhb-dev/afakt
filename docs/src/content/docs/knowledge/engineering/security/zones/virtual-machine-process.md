---
type: Trust Zone
title: "Virtual machine process (Z2)"
sidebar:
  order: 2
description: "The process that runs a guest and emulates its devices, one for each workload."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-26"
x-afakt-id: 01mafc4gspff7831174ra0jrnw
x-afakt-label: Z2
---

# Virtual machine process (Z2)

The process that runs a guest and emulates its devices, one for each workload.

| Trust |
| --- |
| Lost once a guest escapes |

On a Mac, it's a process of Apple's in a macOS sandbox. On Linux, it's Cloud Hypervisor in a sandbox that afakt sets up. Once a guest escapes the hypervisor, the attacker controls this process.

## Boundaries

- Guest to the virtual machine process ([TB1](../boundaries/guest-to-virtual-machine-process.md))
