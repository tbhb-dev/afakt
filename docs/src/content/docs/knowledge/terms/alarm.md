---
type: Term
title: alarm
x-afakt-id: 01mak23wg4f32rmgvmm0z4wg1t
description: A condition that needs a responder to act in time.
x-afakt-term-status: approved
tags: [health]
x-afakt-relations:
  distinct-from: [alert.md, refusal.md]
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:39:32Z"
updated: "2026-12-24"
---

The [architecture](../engineering/architecture/08-crosscutting-concepts.md#faults-alarms-and-authority) describes each alarm with a repository definition and routes an occurrence through a [responder chain](responder-chain.md). An [alert](alert.md) informs without assigning a responder, while a [refusal](refusal.md) blocks an operation. Today afakt reports failures in individual subsystems, and the [fault management design](../engineering/architecture/fdir/index.md) proposes centralized alarms.
