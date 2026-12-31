---
type: Term
title: supervisor-server connection
x-afakt-id: 01majw4zxdfwfv0hghpn081qyw
description: The connection that a supervisor opens to the server.
x-afakt-term-status: approved
tags: [connections]
x-afakt-synonyms:
  - label: supervisor link
    status: deprecated
x-afakt-relations:
  distinct-from: [worker-server-connection.md, proxy-server-connection.md]
generated:
  by: antigravity/gemini-helium
  at: "2026-12-30T15:45:00Z"
updated: "2026-12-30"
---

Today, `afakt-server` listens on the Unix socket `link.sock` on macOS and Linux. That socket has no TLS, and accepts model requests, repository fetches, worker reports, and reserved-start calls over HTTP. In the [approved design](../rfcs/0019-workload-trust-boundary/processes.md#connections-to-the-server), the supervisor has a connection to the server for what comes from afakt itself. Each value of a credential arrives on it, and so do its renewal and its end. Network rules take the same way, while audit records go the other way. The guest's requests take the [proxy-server connection](proxy-server-connection.md) instead, which the proxy has of its own. Unlike the [worker-server connection](worker-server-connection.md), both bypass the worker. That way, a model's answer continues if the worker restarts.

In the first version, the connection is the server's Unix socket on the same host, without TLS. The supervisor runs as the same user as the server, and shows the worker's claim on the start. It only requests the values there, and renewal, withdrawal, rules, and audit records come in [later steps](../rfcs/0019-workload-trust-boundary/steps.md#the-steps). Once a later step encrypts the connections, the server shows a certificate, and the supervisor [a token for the workload API](../rfcs/0023-spiffe-identities/tokens-and-routes.md#audiences). See [workload identity](../engineering/architecture/workloads/identity.md).
