---
type: Term
title: ingress gateway
x-afakt-id: 01majrkvr6feqa6zzy6rkg3tz0
description: The front door of a hosted deployment, where requests from people and their tools come in.
x-afakt-term-status: approved
tags: [deployment, connections]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-24"
---

It's for hosted mode, where any server can answer any request. afakt plans to send the web UI, the command-line tool, session attach, previews, and sign-in through it. It isn't built, and today a client connects to the server directly. See the [deployment view](../engineering/architecture/07-deployment-view.md). [Network ingress](../engineering/architecture/workloads/network-ingress.md) is a different subject: how people reach a port in a workload.
