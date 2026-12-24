---
type: Term
title: guest connection
x-afakt-id: 01majw4zxaeycb1x25gmdkyrq2
description: The guest's connection to its host supervisor.
x-afakt-term-status: approved
tags: [connections]
x-afakt-synonyms:
  - label: hop
    status: deprecated
x-afakt-relations:
  distinct-from: [supervisor-connection.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T01:55:16Z"
updated: "2026-12-24"
---

Today `afakt-guest-init` opens one VM socket connection to [`afakt-workload`](afakt-workload.md), and `yamux` splits it into a stream for each call, without encryption or authentication, as the [command path](../engineering/architecture/workloads/command-path.md) shows. afakt plans to use HTTP/2 over Transport Layer Security (TLS) 1.3 instead, ending in [`afakt-workload-proxy`](afakt-workload-proxy.md), where the guest identifies itself with a client certificate. That replaces the HMAC that the linked design still describes. Egress, control, and tunnels are to run over it. The client and server code for that [connection](../engineering/architecture/workloads/vm-control-api.md#connection) exists, and the guest init and supervisor still use `yamux` on the running path. The [supervisor connection](supervisor-connection.md) is the next one along, from the host to the server.
