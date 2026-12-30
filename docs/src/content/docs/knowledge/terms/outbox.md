---
type: Term
title: outbox
x-afakt-id: 01majw4zy8empbq03tqtsmg7v3
description: A table recording pending events in the transaction that changes their source records.
x-afakt-term-status: approved
tags: [events]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T01:55:16Z"
updated: "2026-12-28"
---

afakt commits each change and its outbox row in the same transaction, so a crash can't separate them. Both databases have the table, and so far only a change of a project, a repository, or what a repository comes from adds a row. It isn't the history of a launch, which consists of [agent launch events](agent-launch-event.md), and nothing publishes its rows yet, because the [outbox relay](outbox-relay.md) that's to do it doesn't exist. See [event delivery](../engineering/architecture/events/delivery.md) for the design.
