---
type: Term
title: built-in deny list
x-afakt-id: 01mak23wg3f15t8knzgjchfx91
description: The addresses the supervisor always refuses to workloads, regardless of policy.
x-afakt-term-status: approved
tags: [network-policy]
x-afakt-synonyms:
  - label: fixed floor
    status: deprecated
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:39:32Z"
updated: "2026-12-24"
---

The [egress design](../engineering/architecture/workloads/network-egress.md#built-in-deny-list) covers loopback and private addresses, as well as ranges for shared provider addresses and link-local services such as cloud metadata. The design calls for the supervisor to refuse a resolved name if any of its addresses are on the list. Workloads have no network egress today.
