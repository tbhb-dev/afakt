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
updated: "2026-12-25"
---

`afakt-guest-init` opens one VM socket connection to [`afakt-workload`](afakt-workload.md) for each boot, and signs in with the certificate of that boot. The connection uses HTTP/2 over Transport Layer Security (TLS) 1.3, and carries control messages, the input and output of commands, and a workload's connections to its model. The [control API](../engineering/architecture/workloads/vm-control-api.md#connection) describes it. Later, it ends in [`afakt-workload-proxy`](afakt-workload-proxy.md), and carries connections to other servers too. The [supervisor connection](supervisor-connection.md) is the next one along, from the host to the server.
