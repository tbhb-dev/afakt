---
type: Term
title: agent launch event
x-afakt-id: 01majw4zygew8b06tt9t07m545
description: One recorded transition in a launch's history.
x-afakt-term-status: approved
tags: [events, agents]
x-afakt-relations:
  distinct-from: [outbox.md, invalidation-event.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T01:55:16Z"
updated: "2026-12-24"
---

Each one records a change of state together with an outcome and a reason. An [invalidation event](invalidation-event.md) only tells clients what to read again, and the [outbox](outbox.md) holds events that still await publication. afakt plans to commit the launch's new state in one transaction with this event and an outbox row. It doesn't keep a launch history yet, but the [runtime view](../engineering/architecture/06-runtime-view.md) describes one.
