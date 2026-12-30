---
type: Term
title: worker-server connection
x-afakt-id: 01majw4zxfes0s1vc4dtrqvht8
description: The connection that a worker opens to the server for registration, reports, identity, and work.
x-afakt-term-status: approved
tags: [connections, deployment]
generated:
  by: antigravity/gemini-helium
  at: "2026-12-30T15:45:00Z"
updated: "2026-12-30"
---

afakt plans for a [worker](worker.md) to dial gRPC over mutual TLS to the server to enroll with a single-use grant, compare builds in a handshake, renew its certificate, relay supervisor certificate requests, and receive workloads from the server. In the design, Temporal runs only in `afakt-server`, and workers don't talk to Temporal. Both ends of the gRPC connection are still missing. Today on `main`, a named [`afakt worker`](afakt-worker.md) on a Mac still takes agent launches from Temporal (`--temporal-address` and `--temporal-namespace`) and runs them one at a time, while named workers on macOS and Linux also send reports and claim, refuse, or update reserved starts over HTTP on `link.sock`. An unnamed worker only answers health checks. A caller can start a launch through the server's Unix socket, but no `afakt` command does that yet. The result comes back on the same socket. See [context and scope](../engineering/architecture/03-context-and-scope.md) and [workload identity](../engineering/architecture/workloads/identity.md).
