---
type: Term
title: control plane
x-afakt-id: 01majrkvr6f61r3ksbsyfpr7h6
description: The part of afakt that decides what runs where and keeps the records.
x-afakt-term-status: approved
tags: [deployment]
x-afakt-relations:
  distinct-from: [data-plane.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-24"
---

It takes in the API, workflows, admission, placement, policy, the database, and the operator's configuration, upgrade, and audit functions. It places work on workers but never runs a workload, so the worker inside [`afakt server`](afakt-server.md) belongs to the [data plane](data-plane.md). afakt has no separate management plane. afakt still has to build much of this list, and local workloads need none of it. See the [solution strategy](../engineering/architecture/04-solution-strategy.md).
