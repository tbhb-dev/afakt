---
type: Term
title: embedded mode
x-afakt-id: 01majrkvr6ft6t1cbzy9cyjnkx
description: A deployment of one server that uses its built-in database, workflow service, and message bus.
x-afakt-term-status: approved
tags: [deployment]
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T01:45:22Z"
updated: "2026-12-24"
---

The built-in services are SQLite, Temporal, and NATS. By default, the database is on disk on a Mac. On Linux and Windows it's in memory, so stopping the server erases it. [`afakt server start`](../../manual/reference/commands/afakt/afakt-server-start.1.md) lists the settings that change this. For workloads, afakt plans to run a [worker](worker.md) beside this server, with a supervisor for each workload, as the [deployment view](../engineering/architecture/07-deployment-view.md) shows.
