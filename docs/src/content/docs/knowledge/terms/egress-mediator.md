---
type: Term
title: egress mediator
x-afakt-id: 01mak23wg2ffe8xfa49e9yy1hy
description: The component of the workload proxy that decides whether a workload's requested outbound connection may proceed, and makes it.
x-afakt-term-status: approved
tags: [network-policy]
x-afakt-relations:
  distinct-from: [built-in-deny-list.md]
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:39:32Z"
updated: "2026-12-24"
---

afakt plans the mediator as [part of the workload proxy](../rfcs/0019-workload-trust-boundary/processes.md#who-does-what). The [network egress design](../engineering/architecture/workloads/network-egress.md#decision-on-the-host) gives it responsibility for destination name resolution and policy checks, including credential rules. It also connects to the destination and passes the data on. The [egress floor](egress-floor.md) and its [built-in deny list](built-in-deny-list.md) limit its decisions. There's no workload proxy yet. Today on `main`, the supervisor of a workload resolves each name, checks each address, and connects, while policies and credential rules don't exist yet.
