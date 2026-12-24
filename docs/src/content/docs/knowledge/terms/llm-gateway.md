---
type: Term
title: LLM gateway
x-afakt-id: 01mak23wfzf6avz99d0hx1knyj
description: The server component that authorizes model requests and forwards them with the provider's credentials.
x-afakt-term-status: approved
tags: [gateways, credentials]
x-afakt-relations:
  distinct-from: [inference-server.md]
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:39:32Z"
updated: "2026-12-24"
---

afakt plans for the gateway to record each request against its launch before forwarding the original body with the correct credentials. The [network credentials design](../engineering/architecture/workloads/network-credentials.md#a-model-request) also requires the gateway to check replies for leaked credentials. The launch selects a named [LLM profile](../engineering/architecture/workloads/network-credentials.md#profiles) that pairs a model provider with a secret. An [inference server](inference-server.md) would run the model itself. On a Mac, `afakt server` takes model requests from supervisors on a Unix socket. No supervisor sends any yet.
