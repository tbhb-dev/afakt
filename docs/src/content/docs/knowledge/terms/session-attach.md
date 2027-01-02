---
type: Term
title: session attach
x-afakt-id: 01majw4zx0ft9ae9dz292s5hyy
description: A connection that replays and follows an agent session.
x-afakt-term-status: approved
x-afakt-everyday-word: true
tags: [sessions]
x-afakt-synonyms:
  - label: attach
    status: admitted
    note: As a verb.
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T01:55:16Z"
updated: "2026-12-24"
---

afakt plans for a client to open one WebSocket and read the transcript from a cursor, first what's there and then what arrives. Clients can watch together, but acting takes the [writer lease](writer-lease.md). It isn't `afakt workload attach`, which is to connect to the bytes of a command. Both are still plans. See the [runtime view](../engineering/architecture/06-runtime-view.md) and [command execution](../engineering/architecture/workloads/command-execution.md).
