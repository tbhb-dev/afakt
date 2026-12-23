---
type: Threat Actor
title: "Hostile code in a guest (TA1)"
sidebar:
  order: 1
description: "The user ran it there because they don't trust it, or it came with something they do trust."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-22"
x-afakt-id: 01mafc4gsse4yabrnnfhcx8t77
x-afakt-label: TA1
x-afakt-threat-actor-priority: high
---

# Hostile code in a guest (TA1)

The user ran it there because they don't trust it, or it came with something they do trust.

| Priority |
| --- |
| High |

## Starts with

Code execution in the container. The model assumes that it becomes root in the guest.

## Wants

The user's files and credentials on the Mac, or another workload.

## Threats

- Host process taken over by a guest ([R1](../threats/host-process-takeover.md))
- Virtual machine process taken over by a guest ([R2](../threats/virtual-machine-process-takeover.md))
- Misleading terminal output from a guest ([R3](../threats/misleading-terminal-output.md))
- Mac exhausted by workloads ([R6](../threats/mac-exhaustion.md))
- Stop delayed by a guest ([R7](../threats/delayed-stop.md))
