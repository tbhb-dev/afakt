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

The [egress design](../engineering/architecture/workloads/network-egress.md#built-in-deny-list) covers loopback and private addresses, shared addresses of providers, link-local ones such as those of cloud metadata services, multicast, and every range in the registries of special addresses. Local workloads have this check today. Their supervisor refuses a resolved name if any of its addresses is on the list. For a local workload, a person can pass `--allow-private ADDRESS:PORT` at launch to allow one private IPv4 address (RFC 1918) and nonzero port, except the host's own addresses.
