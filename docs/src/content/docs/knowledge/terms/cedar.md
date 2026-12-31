---
type: Term
title: Cedar
x-afakt-id: 01mak23wg3ezx87ajdxab4njey
description: The policy language used to express authorization rules.
x-afakt-term-status: approved
tags: [network-policy]
sources:
  - resource: https://docs.cedarpolicy.com/
    title: Cedar documentation
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:39:32Z"
updated: "2026-12-24"
---

afakt plans to translate [network policy rules](../engineering/architecture/workloads/network-policies.md#cedar) into Cedar and to have the [workload proxy](afakt-workload-proxy.md) enforce them for outbound connections. That's a [later step](../rfcs/0019-workload-trust-boundary/steps.md#the-steps). Network rules in the proxy still need a design of their own. The [built-in deny list](built-in-deny-list.md) applies before Cedar can allow a connection. The [solution strategy](../engineering/architecture/04-solution-strategy.md#technology-choices) also proposes Cedar for API admission. Workloads on main connect out today without Cedar, and the built-in deny list is their only rule.
