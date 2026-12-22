---
type: Threat Model
title: "Threat actors"
sidebar:
  order: 3
description: Who attacks a local workload, what each starts with, what it wants and how it gets in.
tags: [afakt, security, threat-model, maestro]
status: draft
updated: "2026-12-22"
---

# Phase 3: Threat actors

This phase follows MAESTRO's threat actor analysis (playbook 06, phase 3).

| ID | Actor | Starts with | Wants | Priority |
| --- | --- | --- | --- | --- |
| TA1 | **Hostile code in a guest.** The user ran it there because they don't trust it, or it came with something they do trust | Code execution in the container. The model assumes that it becomes root in the guest | The user's files and credentials on the Mac, or another workload | High |
| TA2 | **Image publisher.** Someone who can publish to afakt's image repositories without being afakt's CI | The guest's kernel and system disk, before any command runs | The same as TA1, on each Mac that creates a workload | Medium |
| TA3 | **Runaway program.** It has no attacker behind it. It loops, fills its disk, or never ends | Code execution in the container | Nothing | Medium |
| TA4 | **Another account on the Mac** | A shell on the same Mac, without the user's rights | The user's workloads | Low |

An attacker on the internet has no direct way in, because a local workload doesn't listen on a network and the guest has no network interface. Such an attacker has to become TA1 or TA2 first.

Hostile code in a guest also has no network to send data over. Its way out is through the host processes that read what it sends.

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
