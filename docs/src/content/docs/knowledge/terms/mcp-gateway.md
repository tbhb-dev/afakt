---
type: Term
title: MCP gateway
x-afakt-id: 01mak23wg0e798c0cyrh6h4b5x
description: The service through which a launch calls authorized upstream tools using the Model Context Protocol.
x-afakt-term-status: approved
tags: [gateways]
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:39:32Z"
updated: "2026-12-24"
---

In the [tool call design](../engineering/architecture/06-runtime-view.md#tool-call), the proxy receives calls at `mcp.afakt.internal` and passes them to the gateway on the server. The gateway uses the launch's [tool table](tool-table.md) to resolve each tool name. It records its decision before calling the tool with the upstream credential. A call that needs [tool approval](tool-approval.md) waits for it there. Workloads can't reach it today.
