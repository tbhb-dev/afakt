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
updated: "2026-12-24"
---

afakt plans a row for every write to the store, in the same transaction. A change and its row commit together or not at all, so no crash can separate the two. Both databases have the table and the code to write a row with a change, but nothing in afakt calls that code yet. It isn't the history of a launch, which consists of [agent launch events](agent-launch-event.md), and the [outbox relay](outbox-relay.md) is to publish its rows. See [records, outbox, and events](../engineering/architecture/08-crosscutting-concepts.md) for the design.
