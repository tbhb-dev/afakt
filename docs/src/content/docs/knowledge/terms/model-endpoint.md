---
type: Term
title: model endpoint
x-afakt-id: 01mak23wfyemhtfe23gbsv54pn
description: The workload proxy endpoint that receives model requests from a workload.
x-afakt-term-status: approved
tags: [gateways]
x-afakt-synonyms:
  - label: door
    status: deprecated
x-afakt-relations:
  distinct-from: [llm-gateway.md, mcp-gateway.md]
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:39:32Z"
updated: "2026-12-24"
---

afakt plans for the endpoint at `llm.afakt.internal` to end the encrypted session and check the request headers. The proxy passes the request along the [proxy-server connection](proxy-server-connection.md) to the [LLM gateway](llm-gateway.md), which decides whether it can go to the provider. The [network credentials design](../engineering/architecture/workloads/network-credentials.md#a-model-request) covers model requests, while a separate endpoint would receive tool calls for the [MCP gateway](mcp-gateway.md). There's no proxy yet. Today, the supervisor takes these requests for a workload with an [LLM profile](llm-profile.md).
