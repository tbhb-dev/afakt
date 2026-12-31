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

afakt plans for the endpoint at `llm.afakt.internal` to end the encrypted session and check the request headers. The proxy passes the request along the [proxy-server connection](proxy-server-connection.md) to the [LLM gateway](llm-gateway.md), which decides whether it can go to the provider. The [network credentials design](../engineering/architecture/workloads/network-credentials.md#a-model-request) covers model requests. In that plan, the endpoint is one handler on the [listener that the proxy shares](../rfcs/0009-credential-brokering/proxy.md#one-proxy-with-the-llm-gateway) with brokered credentials, with the same [workload certificate authority](workload-certificate-authority.md). For the workload's account, [choosing the provider and renewing sign-ins](../rfcs/0009-credential-brokering/rules.md#model-accounts-and-llmprofile) stay with the LLM gateway, as does counting the spending. A separate endpoint would receive tool calls for the [MCP gateway](mcp-gateway.md). The released `afakt-workload` is one process, and takes these requests itself for a workload with an [LLM profile](llm-profile.md). In the [new programs of RFC-0018](../rfcs/0018-module-layout/index.md), which aren't the ones in use yet, the proxy takes them. It has no sandbox, and passes them to the server's Unix socket without encryption.
