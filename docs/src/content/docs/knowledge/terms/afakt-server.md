---
type: Term
title: afakt server
x-afakt-id: 01majrkvr5ernsefrsy29xkahk
description: The process that serves afakt's API and coordinates work.
x-afakt-term-status: approved
tags: [programs, deployment]
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T08:13:19Z"
updated: "2026-12-30"
---

Today [`afakt server`](../../manual/reference/commands/afakt/afakt-server-start.1.md) locks its database and recovers secrets at startup, then answers health checks and GitHub webhooks. On its Unix socket, it also lists and shows secrets to its own user, without their values. Behind a PostgreSQL connection pool with no direct address, it takes no lock and leaves secrets unavailable. It doesn't run or start a [worker](worker.md). The server is a program of its own, `afakt-server`, which `afakt server start` starts from its own folder. In the [planned design](../engineering/architecture/05-building-block-view.md), this process also gets the model and MCP gateways and the web UI, and it's where [worker-server](worker-server-connection.md) and [supervisor-server](supervisor-server-connection.md) connections end and agent sessions get a Cedar check on each operation.
