---
type: Trust Zone
title: "Internet (Z6)"
sidebar:
  order: 6
description: "Every public address that a program in a workload connects to, and each private one that the user allowed."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-25"
x-afakt-id: 01maq9kraefybvzmxt41rhp6jj
x-afakt-label: Z6

---

# Internet (Z6)

Every public address that a program in a workload connects to, and each private one that the user allowed.

| Trust |
| --- |
| External |

afakt doesn't know who runs a server there, and doesn't check what it answers.

## Boundaries

- Supervisor to the internet ([TB8](../boundaries/supervisor-to-internet.md))
