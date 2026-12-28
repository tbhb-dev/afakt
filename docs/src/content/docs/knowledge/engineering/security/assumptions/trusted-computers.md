---
type: Security Assumption
title: "Trusted computers and accounts (A1)"
sidebar:
  order: 1
description: "The user trusts their own computers, and every account on them."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-28"
x-afakt-id: 01mafc4gswfzbv5z51mmpbp7c6
x-afakt-label: A1
x-afakt-relations:
  relied-on-by:
    - ../boundaries/local-process-to-supervisor.md
    - ../boundaries/supervisor-to-server.md
    - ../boundaries/server-and-workers-to-temporal.md
---

# Trusted computers and accounts (A1)

The user trusts their own computers, and every account on them. That's the computer with the server, and each one with a worker. They also trust everybody who can connect to their [Temporal service](../zones/temporal-service.md), because Temporal has no sign-in.

For that reason, no threat in this model starts with one of these accounts. [TB4](../boundaries/local-process-to-supervisor.md), [TB6](../boundaries/supervisor-to-server.md), and [TB12](../boundaries/server-and-workers-to-temporal.md) rely on that.

afakt still closes its files and sockets to other accounts. That's a precaution, and nothing in this model depends on it.

## If it's wrong

Whoever controls the user's account has their files and credentials, and can replace afakt itself. Nothing that afakt does can prevent that. From another account on the computer, somebody can start agents through Temporal, and read the prompts and results of earlier ones.
