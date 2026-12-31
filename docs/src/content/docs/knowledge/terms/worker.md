---
type: Term
title: worker
x-afakt-id: 01majrkvr6f7dshf1wgae6qjrc
description: A registered resource through which a server runs workloads on one host.
x-afakt-term-status: approved
tags: [deployment, workloads]
x-afakt-relations:
  distinct-from: [afakt-worker.md]
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T01:45:22Z"
updated: "2026-12-31"
---

The [`afakt worker`](afakt-worker.md) program is the daemon for a worker. The host is the operating system and hardware underneath. In the new programs, a worker [joins](../rfcs/0023-spiffe-identities/joining.md) its [server](afakt-server.md) once, with a worker token. The join creates the worker on the server, which makes its ID, and no report creates or renames one. On `main`, today's named `afakt worker` on a Mac or Linux still registers with the server with its first report, which has its labels and a `Ready` condition. It then reports again after each answer, at most once in ten seconds, for as long as it runs. Only a worker on a Mac takes launches, one at a time, and it says that it isn't ready while a workload has that slot. One on Linux says that it isn't ready. Each report has the computer's processors and memory, and the share of them that [workloads](workload.md) can get after the owner's reserve.

A person sees the workers that nobody has removed with [`afakt worker list`](../../manual/reference/commands/afakt/afakt-worker-list.1.md): each one's labels, readiness, and last report. Much as on a Kubernetes node, a worker sets the labels `os`, `architecture`, and `hypervisor` about itself, and a person can't change those three. With [`afakt worker label`](../../manual/reference/commands/afakt/afakt-worker-label.1.md), a person adds, changes, and removes others on the server, and no report of the worker changes them. To close a worker to new workloads, a person runs [`afakt worker cordon`](../../manual/reference/commands/afakt/afakt-worker-cordon.1.md). What runs there goes on. [`afakt worker uncordon`](../../manual/reference/commands/afakt/afakt-worker-uncordon.1.md) opens it again. Until the server chooses workers, a closed worker still gets the launches that specify it. [`afakt worker remove`](../../manual/reference/commands/afakt/afakt-worker-remove.1.md) removes one that doesn't come back, which frees its name. While the server has workloads on it, that takes `--force`, which marks them as `lost`. A removed `afakt worker` that still runs registers again as a new one, with another ID, open, and without the labels of people. A removed `afakt-worker-next` ends its virtual machines and keeps their disks. It then forgets its server and waits for another join.

In the design, each worker enrolls and reports its capacity and instances to the server, even on the server's own machine. The worker learns about reservations and stops in the answers to its [open reports](../engineering/architecture/workloads/scheduling.md#reports). It claims a reservation before it can boot the workload.
