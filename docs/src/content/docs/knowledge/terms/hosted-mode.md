---
type: Term
title: hosted mode
x-afakt-id: 01majrkvr6erntpb008p9ajrg2
description: A deployment in which servers share external database, workflow, and messaging services.
x-afakt-term-status: approved
tags: [deployment]
x-afakt-relations:
  distinct-from: [embedded-mode.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-24"
---

The shared services are PostgreSQL, a Temporal cluster, and a replicated NATS JetStream cluster. A server can use external services today, but [only one server at a time](../../manual/reference/commands/afakt/afakt-server-start.1.md) can use a database. That rule has a gap. Through a PostgreSQL connection pool without a direct address, afakt can't enforce it. afakt plans to run one or more servers behind an [ingress gateway](ingress-gateway.md), as the [deployment view](../engineering/architecture/07-deployment-view.md) shows. In [embedded mode](embedded-mode.md), one server brings its own services.
