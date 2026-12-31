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
x-afakt-relations:
  distinct-from: [supervisor-server-connection.md]
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-30T16:28:36Z"
updated: "2026-12-31"
---

`afakt-guest-init` opens one VM socket connection to [`afakt-workload`](afakt-workload.md) for each boot, and signs in with the certificate of that boot. Control messages and command input and output travel over HTTP/2 with Transport Layer Security (TLS) 1.3. Workloads can open `CONNECT` [tunnels](tunnel.md) to public addresses and to their model. These are the programs in use. In the new ones, the guest [serves an HTTP API](../engineering/architecture/workloads/vm-control-api.md#which-program-speaks-which). Once [`afakt-workload-proxy`](afakt-workload-proxy.md) exists, the connection ends there as the guest-proxy connection. The [supervisor-server connection](supervisor-server-connection.md) is the next connection along, from the host to the server.
