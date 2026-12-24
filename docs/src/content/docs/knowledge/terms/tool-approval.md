---
type: Term
title: tool approval
x-afakt-id: 01mak23wg0faptaj3e3rk4h2r3
description: Permission to carry out one pending tool call.
x-afakt-term-status: approved
tags: [gateways, sessions]
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:39:32Z"
updated: "2026-12-24"
---

Under the [tool call design](../engineering/architecture/06-runtime-view.md#tool-call), an unattended profile rule or the holder of the session's [writer lease](writer-lease.md) can give approval. Approval satisfies a condition of the launch's existing permissions and applies only to the waiting call. The [MCP gateway](mcp-gateway.md) has yet to support this flow.
