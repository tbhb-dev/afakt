---
type: Threat Actor
title: "Runaway program (TA3)"
sidebar:
  order: 3
description: "A program without an attacker behind it, which loops, fills its disk, or never ends."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-26"
x-afakt-id: 01mafc4gsvfh481wpp7awfnqgs
x-afakt-label: TA3
x-afakt-threat-actor-priority: medium
---

# Runaway program (TA3)

A program without an attacker behind it, which loops, fills its disk, or never ends.

| Priority |
| --- |
| Medium |

## Starts with

Code execution in the container.

## Wants

Nothing.

## Threats

- Computer exhausted by workloads ([R6](../threats/host-exhaustion.md))
- Model credential misused ([R9](../threats/model-credential-misuse.md))
- Attacks on other computers by a guest ([R10](../threats/attacks-on-other-computers.md))
