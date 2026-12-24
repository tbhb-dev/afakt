---
type: Term
title: agent responder
x-afakt-id: 01mak23wg5e9c9et2esxyjda9m
description: An agent launch that handles an alarm under a specified procedure and authority.
x-afakt-term-status: approved
tags: [health, agents]
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:39:32Z"
updated: "2026-12-24"
---

The [alarm design](../engineering/architecture/08-crosscutting-concepts.md#faults-alarms-and-authority) gives the launch the alarm's procedure as its skill and limits what it can do by [authority level](authority-level.md). The [fault management design](../engineering/architecture/fdir/index.md) passes the alarm to the operator when the agent can't act or can't resolve it. afakt plans to automate this response.
