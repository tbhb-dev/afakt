---
type: Term
title: agent launch
x-afakt-id: 01majw4zw8fhf8f2vek531p5bq
description: One execution of the harness as the main process of an agent workload.
x-afakt-term-status: approved
tags: [agents, workloads]
x-afakt-relations:
  distinct-from: [agent-session.md]
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T14:40:00Z"
updated: "2026-12-24"
---

A retry or a [continuation](agent-launch-continuation.md) makes a new launch linked to the one before it, which may start the same workload again and reuse its disks. Its states run from `queued` through `placing`, `provisioning`, `running`, and `stopping` to `ended`, with an outcome such as `succeeded`, `failed`, or `lost`. The conversation is the [agent session](agent-session.md), which can go on after the launch ends. Today, a named [`afakt worker`](afakt-worker.md) takes agent launches from Temporal and runs them on its Mac, one at a time. The server takes launch requests on its Unix socket, but no `afakt` command sends one yet, and the server returns a launch's result on the same socket. See [launches](../engineering/architecture/workloads/lifecycle.md) and the [runtime view](../engineering/architecture/06-runtime-view.md).
