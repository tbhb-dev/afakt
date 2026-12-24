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
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-24"
---

The [`afakt worker`](afakt-worker.md) program is the daemon for a worker, and [`afakt server`](afakt-server.md) is to run one inside its own process. The host is the operating system and hardware underneath. afakt plans for each worker to enroll with a server, but nothing registers one today. Some [workload pages](../engineering/architecture/workloads/model.md) use the word for the process that manages the workloads on a host.
