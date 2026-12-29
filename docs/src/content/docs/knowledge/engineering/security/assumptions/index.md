---
type: Threat Model
title: "Assumptions"
sidebar:
  label: Overview
  order: 0
description: "What the threat model takes as true, and what happens if it isn't."
tags: [afakt, security, threat-model, maestro]
status: draft
updated: "2026-12-28"
---

# Assumptions

The model depends on these. Each page says what follows if the assumption is wrong.

| ID | Assumption |
| --- | --- |
| [A1](trusted-computers.md) | The user trusts their own computers, and every account on them |
| [A2](no-secrets-in-guests.md) | The user doesn't put secrets into a guest, by hand or in a commit that they copy |
| [A3](hypervisor-isolation.md) | The hypervisor isolates a guest from the computer and from other guests |
| [A4](registry-serves-published-images.md) | GitHub's container registry serves what afakt's CI published |
| [A5](virtual-machine-process-sandbox.md) | The virtual machine process stays in its sandbox |
| [A6](safe-terminal.md) | A control sequence from a guest can't run code through the user's terminal |
| [A7](provider-keeps-the-credential.md) | The model provider never sends the user's credential back in an answer |

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
