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
updated: "2026-12-31"
---

afakt plans for a [worker](worker.md) to dial the server with HTTP over mutual TLS. On that connection it's to enroll with a single-use grant, report its version, renew its certificate, relay supervisor certificate requests, and receive workloads from the server. The worker keeps a [report](../engineering/architecture/workloads/scheduling.md#reports) open to get reservations and stops, and sends claims and outcomes to the server. In the design, Temporal runs only in `afakt-server`, and workers don't talk to Temporal. In the new programs, `afakt-worker-next` opens this connection to `afakt-server-next` over TLS 1.3. It joins with a [worker token](../rfcs/0023-spiffe-identities/joining.md), and then shows its certificate on every request, such as a renewal, a report, a claim, or a part of the output. The server knows the worker by that certificate alone. Today's programs don't use this connection. On `main`, a named [`afakt worker`](afakt-worker.md) on a Mac still takes agent launches from Temporal (`--temporal-address` and `--temporal-namespace`) and runs them one at a time. Named workers on macOS and Linux send worker reports and start results over HTTP on `link.sock`. An unnamed worker only answers health checks. See [context and scope](../engineering/architecture/03-context-and-scope.md) and [workload identity](../engineering/architecture/workloads/identity.md).
