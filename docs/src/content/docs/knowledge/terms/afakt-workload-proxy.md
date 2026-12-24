---
type: Term
title: afakt-workload-proxy
x-afakt-id: 01majrkvr5fwva1zkc44c81fks
description: A locked-down helper process of the workload supervisor, which parses whatever the guest sends.
x-afakt-term-status: approved
tags: [programs, workloads]
x-afakt-synonyms:
  - label: workload proxy
    status: admitted
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-24"
---

afakt plans this split because a hostile guest attacks the program that reads its messages first, so that program runs without rights on the host. Nobody has built the proxy, and today [`afakt-workload`](afakt-workload.md) reads the guest's messages itself. The [supervision design](../engineering/architecture/workloads/supervision.md) gives the proxy the guest connection, the model endpoint, and the loop that starts and restarts containers.
