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
updated: "2026-12-29"
---

afakt plans for the gateway to record each request against its launch before forwarding the original body with the correct credentials. It passes each reply on [unchanged](../engineering/architecture/workloads/network-credentials.md#the-answer). Each launch is to use one of the [LLM profiles](llm-profile.md) on its agent's list. A profile pairs a model provider with a secret. Workloads can use one already on main. An [inference server](inference-server.md) would run the model itself. On a Mac, `afakt server` takes the model requests of workloads from their supervisors on main, on a Unix socket.
