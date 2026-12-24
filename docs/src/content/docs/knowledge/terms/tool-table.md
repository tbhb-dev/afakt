---
type: Term
title: tool table
x-afakt-id: 01mak23wg0f5ns3nks1vwwbk6x
description: The mapping of tool names exposed to one launch to their upstream servers and tools.
x-afakt-term-status: approved
tags: [gateways]
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:39:32Z"
updated: "2026-12-24"
---

afakt plans for the [MCP gateway](mcp-gateway.md) to build the table at the launch's first tool request and store a digest of it. The table can narrow during the launch but never widen, and every call still has to pass the current policy. The [tool call design](../engineering/architecture/06-runtime-view.md#tool-call) describes those checks, which workloads can't use today.
