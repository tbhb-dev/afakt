---
type: Term
title: provider secret
x-afakt-id: 01mak23wg1fphbw9pgpw2f1bzy
description: A secret containing a model provider's sign-in material or API key.
x-afakt-term-status: approved
tags: [credentials, gateways]
x-afakt-relations:
  distinct-from: [usage-credential.md]
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:39:32Z"
updated: "2026-12-24"
---

The secret types exist today, and afakt plans for an [LLM profile](../engineering/architecture/workloads/network-credentials.md#profiles) to bind each provider to a secret of its required type. In the design, the [LLM gateway](llm-gateway.md) supplies the credential outside the workload, which receives only a placeholder. A [usage credential](usage-credential.md) reads the provider's usage and cost reports.
