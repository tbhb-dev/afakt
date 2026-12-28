---
type: Threat Actor
title: "Image publisher (TA2)"
sidebar:
  order: 2
description: "Someone who can publish to afakt's image repositories without being afakt's CI."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-26"
x-afakt-id: 01mafc4gstf4tb5yb14q5y5371
x-afakt-label: TA2
x-afakt-threat-actor-priority: medium
---

# Image publisher (TA2)

Someone who can publish to afakt's image repositories without being afakt's CI.

| Priority |
| --- |
| Medium |

## Starts with

The guest's kernel and system disk, before any command runs.

## Wants

The same as [TA1](hostile-guest-code.md), on each computer that creates a workload.

## Threats

- Host process taken over by a guest ([R1](../threats/host-process-takeover.md))
- Virtual machine process taken over by a guest ([R2](../threats/virtual-machine-process-takeover.md))
- Misleading terminal output from a guest ([R3](../threats/misleading-terminal-output.md))
- Image that afakt's CI didn't publish ([R4](../threats/unpublished-image.md))
- Attacks on other computers by a guest ([R10](../threats/attacks-on-other-computers.md))
