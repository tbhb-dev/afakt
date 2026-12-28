---
type: Threat Actor
title: "Hostile code in a guest (TA1)"
sidebar:
  order: 1
description: "The user ran it there because they don't trust it, or it came with something they do trust."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-26"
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

Code execution in the container. It can come with a package that a program downloads, or an agent can write it after reading a hostile page. The model assumes that it becomes root in the guest.

## Wants

The user's files and credentials on the computer, what's in the workload, or another workload. Some of it wants to attack others from the user's internet address. With an LLM profile, it can also want the user's account at the model provider.

## Threats

- Host process taken over by a guest ([R1](../threats/host-process-takeover.md))
- Virtual machine process taken over by a guest ([R2](../threats/virtual-machine-process-takeover.md))
- Misleading terminal output from a guest ([R3](../threats/misleading-terminal-output.md))
- Computer exhausted by workloads ([R6](../threats/host-exhaustion.md))
- Stop delayed by a guest ([R7](../threats/delayed-stop.md))
- Data sent out by a guest ([R8](../threats/data-sent-out-by-a-guest.md))
- Model credential misused ([R9](../threats/model-credential-misuse.md))
- Attacks on other computers by a guest ([R10](../threats/attacks-on-other-computers.md))
- GitHub packages token misused ([R11](../threats/packages-token-misuse.md))
- Web UI used by others ([R15](../threats/web-ui-used-by-others.md))
