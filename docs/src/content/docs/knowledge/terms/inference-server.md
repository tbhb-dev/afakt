---
type: Term
title: inference server
x-afakt-id: 01mak23wfzee9bvz3c0xqgzg82
description: A service that runs models on afakt-managed compute.
x-afakt-term-status: draft
tags: [gateways, deployment]
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:39:32Z"
updated: "2026-12-24"
---

The [deployment design](../engineering/architecture/07-deployment-view.md#inference-servers) proposes running models on graphics processors. Under this design, the server alone would call the inference server over gRPC. Clients could use the same API for models that afakt runs and models from a remote provider. The [LLM gateway](llm-gateway.md) authorizes and routes requests, while an inference server runs the model. The design is open.
