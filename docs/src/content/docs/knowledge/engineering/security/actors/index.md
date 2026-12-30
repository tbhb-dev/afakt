---
type: Threat Model
title: "Threat actors"
sidebar:
  label: Overview
  order: 0
description: "Who attacks a local workload or the webhook route, what each starts with and what it wants."
tags: [afakt, security, threat-model, maestro]
status: draft
updated: "2026-12-29"
---

# Threat actors

This part follows MAESTRO's threat actor analysis (playbook 06, phase 3).

| ID | Actor | Priority |
| --- | --- | --- |
| [TA1](hostile-guest-code.md) | Hostile code in a guest | High |
| [TA2](image-publisher.md) | Image publisher | Medium |
| [TA3](runaway-program.md) | Runaway program | Medium |
| [TA4](network-reader.md) | Somebody on the network | Low |
| [TA5](repository-author.md) | Author of a repository | Medium |
| [TA6](internet-stranger.md) | Stranger on the internet | High |
| [TA7](github-user.md) | User of GitHub | Medium |

An attacker on the internet can't connect to a local workload, because it doesn't listen on a network. A program in the workload has to connect to the attacker's server or download their code. That makes the attacker [TA1](hostile-guest-code.md). The other ways in are [TA2](image-publisher.md) and [TA5](repository-author.md).

The server's [webhook route](../boundaries/webhook-sender-to-server.md) is different. Once the operator opens it with a proxy or tunnel, [TA6](internet-stranger.md) and [TA7](github-user.md) can send requests to it.

Hostile code in a guest gets out through the host processes that read what it sends. It can also [send data to any public address](../threats/data-sent-out-by-a-guest.md).

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
