---
type: Trust Zone
title: "Apple's virtual machine process (Z2)"
sidebar:
  order: 2
description: "The process that runs a guest and emulates its devices, one for each workload."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-22"
x-afakt-id: 01mafc4gspff7831174ra0jrnw
x-afakt-label: Z2
---

# Apple's virtual machine process (Z2)

The process that runs a guest and emulates its devices, one for each workload.

| Trust |
| --- |
| Lost once a guest escapes |

macOS sandboxes it. Once a guest escapes the hypervisor, the attacker controls this process.

## Boundaries

- Guest to Apple's virtual machine process ([TB1](../boundaries/guest-to-virtual-machine-process.md))
