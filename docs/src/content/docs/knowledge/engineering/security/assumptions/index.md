---
type: Threat Model
title: "Assumptions"
sidebar:
  label: Overview
  order: 0
description: "What the threat model takes as true, and what happens if it isn't."
tags: [afakt, security, threat-model, maestro]
status: draft
updated: "2026-12-23"
---

# Assumptions

The model depends on these. Each page says what follows if the assumption is wrong.

| ID | Assumption |
| --- | --- |
| [A1](one-person-per-account.md) | One person uses the Mac account that runs afakt |
| [A2](no-secrets-in-guests.md) | The user doesn't paste or pipe secrets into a guest |
| [A3](hypervisor-isolation.md) | Apple's hypervisor isolates a guest from the Mac and from other guests |
| [A4](registry-serves-published-images.md) | GitHub's container registry serves what afakt's CI published |
| [A5](virtual-machine-process-sandbox.md) | Apple's virtual machine process stays in its sandbox |
| [A6](authentic-image-tools.md) | No longer relied on: the user's command path leads to the real versions of the tools that fetch and check images |
| [A7](safe-terminal.md) | A control sequence from a guest can't run code through the user's terminal |

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
