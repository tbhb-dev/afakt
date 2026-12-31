---
type: Term
title: egress floor
x-afakt-id: 01mak23wg2e9bt1qq37m2ff90p
description: The restrictions on outbound connections that no workload policy can relax.
x-afakt-term-status: approved
tags: [network-policy]
x-afakt-relations:
  distinct-from: [built-in-deny-list.md, egress-mediator.md]
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:39:32Z"
updated: "2026-12-24"
---

In the [egress design](../engineering/architecture/workloads/network-egress.md#decision-on-the-host), afakt plans for the [workload proxy](afakt-workload-proxy.md) to check every resolved address against the [built-in deny list](built-in-deny-list.md) before applying workload policy and dialing an address it checked. The deny list specifies the addresses the floor blocks. The [egress mediator](egress-mediator.md) applies the floor when it checks each connection request. Workloads have this check on main today, without a workload policy after it. They have no network interface, as the [manual](../../manual/explanation/workloads/index.md) describes. A person can pass `--allow-private ADDRESS:PORT` at launch to allow a specific private IPv4 address (RFC 1918) and nonzero port, except the host's own addresses.
