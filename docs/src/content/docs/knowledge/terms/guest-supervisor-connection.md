---
type: Term
title: guest-supervisor connection
x-afakt-id: 01majw4zxaeycb1x25gmdkyrq2
description: The connection that a workload guest opens to its supervisor on the host.
x-afakt-term-status: approved
tags: [connections]
x-afakt-synonyms:
  - label: hop
    status: deprecated
  - label: guest connection
    status: deprecated
x-afakt-relations:
  distinct-from: [supervisor-server-connection.md]
generated:
  by: antigravity/gemini-helium
  at: "2026-12-30T15:45:00Z"
updated: "2026-12-30"
---

`afakt-guest-init` opens one VM socket connection to [`afakt-workload`](afakt-workload.md) for each boot, and signs in with the certificate of that boot. The connection uses HTTP/2 over Transport Layer Security (TLS) 1.3, and carries control messages, the input and output of commands, and a workload's connections to its model. The [control API](../engineering/architecture/workloads/vm-control-api.md#connection) describes it. Once [`afakt-workload-proxy`](afakt-workload-proxy.md) exists, the connection ends there as the guest-proxy connection and forwards traffic to other servers too. The [supervisor-server connection](supervisor-server-connection.md) is the next connection along, from the host to the server.
