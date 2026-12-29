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
updated: "2026-12-29"
---

The [`afakt worker`](afakt-worker.md) program is the daemon for a worker. The host is the operating system and hardware underneath. afakt plans for each worker to enroll with a [server](afakt-server.md), also on the server's own machine. Much like a Kubernetes node, it then reports its labels and conditions, and its room for [workloads](workload.md). On `main`, workers don't register yet.
