---
type: Term
title: authority level
x-afakt-id: 01mak23wg6f17s66d7w0jtdtkg
description: The permission required to carry out a response.
x-afakt-term-status: approved
tags: [health]
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:39:32Z"
updated: "2026-12-24"
---

The [response design](../engineering/architecture/08-crosscutting-concepts.md#faults-alarms-and-authority) uses `act-alone`, `act-then-tell`, `act-immediately`, `ask-first`, and `reserved`. The stricter level governs when two apply, and `reserved` leaves the action to the operator. The design calls for stopping or containing a workload without waiting for permission and recording every response. These levels are part of the planned alarm handling.
