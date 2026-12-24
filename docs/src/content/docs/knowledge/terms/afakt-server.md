---
type: Term
title: afakt server
x-afakt-id: 01majrkvr5ernsefrsy29xkahk
description: The control plane process that answers afakt's API requests and gives workers their tasks.
x-afakt-term-status: approved
tags: [programs, deployment]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-24"
---

Today [`afakt server`](../../manual/reference/commands/afakt/afakt-server-start.1.md) locks its database and recovers secrets at startup, then answers health checks and GitHub webhooks. It also runs a Temporal worker in its own process that can create a workload on a Mac with `AFAKT_STORAGE_ASSETS` set, but its API doesn't offer that yet. afakt plans to run a full worker and the model and MCP gateways in this process, according to the [building block view](../engineering/architecture/05-building-block-view.md). In that design it's also where the web UI and the worker and supervisor connections end, and it manages agent sessions with a Cedar check on each operation.
