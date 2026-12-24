---
type: Term
title: afakt server
x-afakt-id: 01majrkvr5ernsefrsy29xkahk
description: The process that serves afakt's API and coordinates work.
x-afakt-term-status: approved
tags: [programs, deployment]
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T01:45:22Z"
updated: "2026-12-24"
---

Today [`afakt server`](../../manual/reference/commands/afakt/afakt-server-start.1.md) locks its database and recovers secrets at startup, then answers health checks and GitHub webhooks. Behind a PostgreSQL connection pool with no direct address, it takes no lock and leaves secrets unavailable. It runs no [worker](worker.md) and never starts one. The server is to become a program of its own, `afakt-server`. In the [planned design](../engineering/architecture/05-building-block-view.md), this process also gets the model and MCP gateways and the web UI, and it's where worker and supervisor connections end and agent sessions get a Cedar check on each operation.
