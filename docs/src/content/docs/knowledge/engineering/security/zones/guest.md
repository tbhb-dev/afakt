---
type: Trust Zone
title: "Guest (Z1)"
sidebar:
  order: 1
description: "The kernel, containerd, the container, and guest root."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-22"
x-afakt-id: 01mafc4gspfg8rwck5qtgyjpre
x-afakt-label: Z1
---

# Guest (Z1)

The kernel, containerd, the container, and guest root.

| Trust |
| --- |
| Untrusted |

It's one zone, without a boundary inside it. The model assumes that code in the guest becomes root.

## Boundaries

- Guest to Apple's virtual machine process ([TB1](../boundaries/guest-to-virtual-machine-process.md))
- Guest to supervisor ([TB2](../boundaries/guest-to-supervisor.md))
- Guest to `afakt` and the terminal ([TB3](../boundaries/guest-to-terminal.md))
