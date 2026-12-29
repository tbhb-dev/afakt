---
type: Term
title: agent spec
x-afakt-id: 01mazybemfemyar5c71sasbknz
description: What a caller sends to create an agent.
x-afakt-term-status: approved
tags: [agents, workloads]
x-afakt-relations:
  distinct-from: [agent.md]
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T04:05:00Z"
updated: "2026-12-29"
---

An agent spec says what the [agent](agent.md) should do, with which [harness](agent-harness.md) and [LLM profile](llm-profile.md), and for how long. It can contain the spec of a [workload](workload.md), as a Kubernetes Job contains the template of its pod. From that template, each [launch](agent-launch.md) of the agent gets a workload. But unlike in a Job, this part is optional. The agents layer fills in what the caller leaves out. afakt plans to keep the spec unchanged beside the version with every default filled in. Nobody can create an agent this way yet. [Agent execution](../engineering/architecture/agents/execution.md#the-agent-spec) describes the design.
