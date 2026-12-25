---
type: Threat Model
title: "Threat actors"
sidebar:
  label: Overview
  order: 0
description: "Who attacks a local workload, what each starts with and what it wants."
tags: [afakt, security, threat-model, maestro]
status: draft
updated: "2026-12-25"
---

# Threat actors

This part follows MAESTRO's threat actor analysis (playbook 06, phase 3).

| ID | Actor | Priority |
| --- | --- | --- |
| [TA1](hostile-guest-code.md) | Hostile code in a guest | High |
| [TA2](image-publisher.md) | Image publisher | Medium |
| [TA3](runaway-program.md) | Runaway program | Medium |
| [TA4](another-mac-account.md) | Another account on the Mac | Low |
| [TA5](repository-author.md) | Author of a repository | Medium |

An attacker on the internet has no direct way in, because a local workload doesn't listen on a network and the guest has no network interface. Such an attacker has to become [TA1](hostile-guest-code.md), [TA2](image-publisher.md), or [TA5](repository-author.md) first.

Hostile code in a guest gets out through the host processes that read what it sends. With an LLM profile, it can also [send data to the model provider](../threats/data-sent-to-the-model-provider.md).

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
