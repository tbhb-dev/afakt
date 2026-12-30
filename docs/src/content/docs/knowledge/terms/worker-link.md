---
type: Term
title: worker link
x-afakt-id: 01majw4zxfes0s1vc4dtrqvht8
description: The connection a worker opens to the server for enrollment, workload reports, and control.
x-afakt-term-status: approved
tags: [connections, deployment]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T01:55:16Z"
updated: "2026-12-29"
---

afakt plans for a [worker](worker.md) to dial it with gRPC over mutual TLS, enroll with a single-use grant, compare builds in a handshake, and renew its certificate. The worker also passes a supervisor's certificate requests on to the server. It keeps a [report](../engineering/architecture/workloads/scheduling.md#reports) open to get reservations and stops and sends claims and outcomes to the server. Both ends of this code are still missing. Today, a named [`afakt worker`](afakt-worker.md) on a Mac takes agent launches from Temporal and runs them, one at a time. One on Linux only reports to the server, and an unnamed worker only answers health checks. A caller can start a launch through the server's Unix socket, but no `afakt` command does that yet. The result comes back on the same socket. See [context and scope](../engineering/architecture/03-context-and-scope.md) and [workload identity](../engineering/architecture/workloads/identity.md).
