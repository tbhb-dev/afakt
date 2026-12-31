---
type: Term
title: worker-server connection
x-afakt-id: 01majw4zxfes0s1vc4dtrqvht8
description: The connection that a worker opens to the server for registration, reports, identity, and work.
x-afakt-term-status: approved
tags: [connections, deployment]
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-30T16:28:36Z"
updated: "2026-12-30"
---

afakt plans for a [worker](worker.md) to dial the server with HTTP over TLS. It [joins once with a worker token](../rfcs/0023-spiffe-identities/joining.md), and then shows the certificate that it got, so the connection has mutual TLS. On that connection, it's to report its version and renew its certificate. The server also sends it workloads there. An answer to a claim also has a [token for the workload's supervisor](../rfcs/0023-spiffe-identities/lifecycle.md#the-start-of-a-workload). That supervisor renews it by itself, and has the worker [request a new one](../rfcs/0023-spiffe-identities/lifecycle.md#restarts) after a restart of the server, for example. The worker keeps a [report](../engineering/architecture/workloads/scheduling.md#reports) open to get reservations and stops, and sends claims and outcomes to the server. In the design, Temporal runs only in `afakt-server`, and workers don't talk to Temporal. Both ends of the mutual TLS connection are still missing. Today on `main`, a named [`afakt worker`](afakt-worker.md) on a Mac still takes agent launches from Temporal (`--temporal-address` and `--temporal-namespace`) and runs them one at a time. Named workers on macOS and Linux send worker reports and start results over HTTP on `link.sock`. An unnamed worker only answers health checks. See [context and scope](../engineering/architecture/03-context-and-scope.md) and [workload identity](../engineering/architecture/workloads/identity.md).
