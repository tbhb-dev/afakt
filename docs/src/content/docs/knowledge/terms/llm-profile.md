---
type: Term
title: LLM profile
x-afakt-id: 01map7z00xfs59es36b08778jw
description: A named pairing of an LLM provider with one of its secrets.
x-afakt-term-status: approved
tags: [credentials, gateways]
x-afakt-relations:
  distinct-from: [agent-profile.md]
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T09:19:48Z"
updated: "2026-12-29"
---

An example is `claude-code:primary`, with the provider before the colon and a chosen name after it. With a second profile for the same provider, a person can use another subscription. The profile refers to a [provider secret](provider-secret.md), and never contains it. The [LLM gateway](llm-gateway.md) puts the credential in place of the placeholder in a workload's model requests, outside the workload. An [agent profile](agent-profile.md) is something else: afakt plans it for the defaults and limits of an agent, and the list of LLM profiles that the agent can use is one of them. Today, [`afakt llm profile create`](../../manual/reference/commands/afakt/afakt-llm-profile-create.1.md) creates LLM profiles, and workloads on main can use those for `claude-code`. More details are in the [design of network credentials](../engineering/architecture/workloads/network-credentials.md#profiles).
