---
type: Term
title: alert
x-afakt-id: 01mak23wg4fda8cz691m60j98j
description: A condition reported for awareness without an assigned responder.
x-afakt-term-status: approved
x-afakt-everyday-word: true
tags: [health]
x-afakt-relations:
  distinct-from: [refusal.md]
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:39:32Z"
updated: "2026-12-24"
---

The [architecture](../engineering/architecture/08-crosscutting-concepts.md#faults-alarms-and-authority) uses alerts for awareness. Readers can leave an alert unacknowledged without triggering escalation. An [alarm](alarm.md) asks someone to act, and a [refusal](refusal.md) is a decision that already blocked the operation. The [fault management design](../engineering/architecture/fdir/index.md) proposes centralized reporting.
