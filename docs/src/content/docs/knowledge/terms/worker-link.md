---
type: Term
title: worker link
x-afakt-id: 01majw4zxfes0s1vc4dtrqvht8
description: The connection a worker opens to the server for registration and identity management.
x-afakt-term-status: approved
tags: [connections, deployment]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T01:55:16Z"
updated: "2026-12-24"
---

afakt plans for a [worker](worker.md) to dial it with gRPC over mutual TLS, enroll with a single-use grant, compare builds in a handshake, and renew its certificate. In the design, the worker also passes a supervisor's certificate requests on to the server. Both ends of this code are still missing. Today, a named [`afakt worker`](afakt-worker.md) takes agent launches from Temporal and runs them on its Mac, one at a time, while an unnamed worker only answers health checks. The server takes launch requests on its Unix socket, but no `afakt` command sends one yet, and the server returns a launch's result on the same socket. See [context and scope](../engineering/architecture/03-context-and-scope.md) and [workload identity](../engineering/architecture/workloads/identity.md).
