---
type: Term
title: embedded mode
x-afakt-id: 01majrkvr6ft6t1cbzy9cyjnkx
description: The way of running afakt as one server that brings its own database, Temporal service, and NATS.
x-afakt-term-status: approved
tags: [deployment]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-24"
---

The built-in services are SQLite, Temporal, and NATS. By default the database is in memory, so stopping the server erases it. [`afakt server start`](../../manual/reference/commands/afakt/afakt-server-start.1.md) lists the settings that keep it on disk. afakt plans to run a worker inside this server, and workload supervisors beside it, as the [deployment view](../engineering/architecture/07-deployment-view.md) shows.
