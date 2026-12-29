---
type: Term
title: agent
x-afakt-id: 01majw4zvtfffr5g4t34jtwhsr
description: A lasting identity with its own configuration, history, and entitlements.
x-afakt-term-status: approved
tags: [agents]
x-afakt-relations:
  distinct-from: [agent-harness.md, agent-launch.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T01:55:16Z"
updated: "2026-12-29"
---

A caller creates an agent with an [agent spec](agent-spec.md), and afakt runs it in one or more [launches](agent-launch.md), one after another. It's an identity for an AI model that reasons and acts, while the [harness](agent-harness.md) is the program that runs it. afakt plans to fix an agent's rights when it creates the agent. They can only shrink after that. In the plan, a workload also serves at most one agent, from its creation to its end. One agent may use more than one provider, with one for each workload. afakt can't create an agent yet, and [agent identity](../engineering/architecture/agents/identity.md) describes the design.
