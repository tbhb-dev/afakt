---
type: Term
title: egress mediator
x-afakt-id: 01mak23wg2ffe8xfa49e9yy1hy
description: The supervisor component that decides whether a workload's requested outbound connection may proceed.
x-afakt-term-status: approved
tags: [network-policy]
x-afakt-relations:
  distinct-from: [built-in-deny-list.md]
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:39:32Z"
updated: "2026-12-24"
---

The [network egress design](../engineering/architecture/workloads/network-egress.md#decision-on-the-host) gives the mediator responsibility for destination name resolution and policy checks, including credential rules. The [egress floor](egress-floor.md) and its [built-in deny list](built-in-deny-list.md) limit its decisions, and the supervisor transfers data after the mediator allows a connection. Today on `main`, the supervisor of a workload resolves each name and checks each address, while policies and credential rules don't exist yet.
