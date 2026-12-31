---
type: Term
title: agent launch
x-afakt-id: 01majw4zw8fhf8f2vek531p5bq
description: One run of an agent's harness, as the main process of one workload instance.
x-afakt-term-status: approved
tags: [agents, workloads]
x-afakt-relations:
  distinct-from: [agent-session.md]
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T14:40:00Z"
updated: "2026-12-29"
---

A caller creates an [agent task](agent-task.md) or [agent conversation](agent-conversation.md), and the server creates the launches. In the plan, a task has its first launch from the start, in the state `Queued`, and a conversation gets one with a message. An [instance](workload-instance.md) runs at most one launch, which also goes on after a resume from memory. Another try gives the same [agent](agent.md) another launch in a new instance of its workload, on the same disks, for example as a [continuation](agent-launch-continuation.md). A launch ends with an outcome such as `Succeeded`, `Failed`, `Refused`, or `Lost`. The conversation is the [agent session](agent-session.md), which can go on after the launch ends. Today, only a named [`afakt worker`](afakt-worker.md) on a Mac takes agent launches from Temporal. It runs them one at a time. A caller can start a launch through the server's Unix socket, but no `afakt` command does that yet. Its workspace is empty, or has a commit of a repository on the server's computer. The result comes back on the same socket. See [launches](../engineering/architecture/agents/tasks-and-conversations.md#launches) and [agent execution](../engineering/architecture/agents/execution.md).
