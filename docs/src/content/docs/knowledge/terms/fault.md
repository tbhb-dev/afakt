---
type: Term
title: fault
x-afakt-id: 01mak23wg4fv6b2m5k2jkq9rp7
description: A known failure condition that can harm afakt's work.
x-afakt-term-status: approved
tags: [health]
x-afakt-relations:
  distinct-from: [alarm.md, alert.md, refusal.md, detector.md]
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:39:32Z"
updated: "2026-12-24"
---

Conditions in the [fault catalog](/knowledge/engineering/faults/) include a full disk and other situations afakt may fail to detect or handle. Faults can turn up through a [detector](detector.md) or during normal work. While an [alarm](alarm.md) calls for a response and an [alert](alert.md) informs, a [refusal](refusal.md) means a guard enforced a limit. The [fault page rules](../processes/fault-management/fault-pages.md) explain how to record the condition and its current handling.
