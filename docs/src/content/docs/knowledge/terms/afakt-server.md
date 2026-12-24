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

Today [`afakt server`](../../manual/reference/commands/afakt/afakt-server-start.1.md) locks its database and recovers secrets at startup, then answers health checks and GitHub webhooks. It also runs a Temporal worker in its own process that can create a workload on a Mac with `AFAKT_STORAGE_ASSETS` set, but its API doesn't offer that yet. afakt plans to remove that worker. The server is to become a program of its own, `afakt-server`, which never starts a worker. The plan is also to run the model and MCP gateways in this process, according to the [building block view](../engineering/architecture/05-building-block-view.md). In that design it's also where the web UI and the worker and supervisor connections end, and it manages agent sessions with a Cedar check on each operation.
