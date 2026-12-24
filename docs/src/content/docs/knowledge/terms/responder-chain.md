---
type: Term
title: responder chain
x-afakt-id: 01mak23wg5fqf8q7pq8bpvzdqc
description: The ordered responders responsible for an alarm, ending with the operator.
x-afakt-term-status: approved
tags: [health]
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:39:32Z"
updated: "2026-12-24"
---

The [fault management design](../engineering/architecture/fdir/index.md) sends an alarm to an [agent responder](agent-responder.md) first when one can act. The operator receives the alarm if nobody earlier in the chain can resolve it. afakt has yet to route alarms through a responder chain.
