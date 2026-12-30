---
type: Term
title: supervisor connection
x-afakt-id: 01majw4zxdfwfv0hghpn081qyw
description: The authenticated connection a supervisor opens to the server.
x-afakt-term-status: approved
tags: [connections]
x-afakt-synonyms:
  - label: supervisor link
    status: deprecated
x-afakt-relations:
  distinct-from: [worker-link.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T01:55:16Z"
updated: "2026-12-24"
---

In afakt's plan, it's HTTP/2 over TLS with a certificate on both ends, for control, tunnels, and gateway requests. It goes around the worker, unlike the [worker link](worker-link.md), and a model's answer goes on while the worker restarts. No supervisor opens one yet. On macOS and Linux, the server on main already takes model requests from workloads on a Unix socket, without TLS. [Network egress](../engineering/architecture/workloads/network-egress.md) and [workload identity](../engineering/architecture/workloads/identity.md) have the details.
