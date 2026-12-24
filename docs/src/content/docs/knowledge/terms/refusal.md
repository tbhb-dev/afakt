---
type: Term
title: refusal
x-afakt-id: 01mak23wg5e6fb2r2s6bxhge7n
description: A deliberate denial caused by an operating limit or interlock.
x-afakt-term-status: approved
tags: [health]
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:39:32Z"
updated: "2026-12-24"
---

A [fault](fault.md) is a failure condition, while a refusal means a guard worked as designed. [`workload list`](../../manual/reference/commands/afakt/afakt-workload-list.1.md) rejects a limit below one. The [fault manager design](../engineering/architecture/fdir/responses.md) also proposes refusing work when a known fault makes it unsafe to proceed.
