---
type: Term
title: agent launch
x-afakt-id: 01majw4zw8fhf8f2vek531p5bq
description: One run of an agent's harness, as the main process of one workload.
x-afakt-term-status: approved
tags: [agents, workloads]
x-afakt-relations:
  distinct-from: [agent-session.md]
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T14:40:00Z"
updated: "2026-12-29"
---

A caller creates an [agent](agent.md), and afakt creates the launches for it, as a Kubernetes Job creates its pods. In the plan, the first launch is there from the start, in the state `queued`. More work or another try gives the same agent another launch, for example a [continuation](agent-launch-continuation.md), which may start the same workload again and reuse its disks. A launch ends with an outcome such as `succeeded`, `failed`, `refused`, or `lost`. The conversation is the [agent session](agent-session.md), which can go on after the launch ends. Today, a named [`afakt worker`](afakt-worker.md) takes agent launches from Temporal and runs them on its Mac, one at a time. A caller can start a launch through the server's Unix socket, but no `afakt` command does that yet. The launch starts in an empty workspace, or in a commit of a repository on the server's computer. The result comes back on the same socket. See [agent execution](../engineering/architecture/agents/execution.md).
