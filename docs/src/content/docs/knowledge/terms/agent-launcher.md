---
type: Term
title: agent launcher
x-afakt-id: 01majw4zwneynv46206fy5cwkq
description: The workflow responsible for preparing, running, and finishing a launch.
x-afakt-term-status: approved
tags: [agents, workloads]
x-afakt-relations:
  distinct-from: [agent-dispatcher.md, afakt-launch.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T01:55:16Z"
updated: "2026-12-24"
---

The [agent dispatcher](agent-dispatcher.md) admits the request and picks a worker. It also finalizes the spec of the launch. The launcher first sets up the workspace and the workload for the harness to run in. After running it, the launcher collects the result and cleans up. It isn't [`afakt-launch`](afakt-launch.md), the small program that starts a command inside a container. afakt plans to run this workflow for each launch, with its activities on a worker, as the [runtime view](../engineering/architecture/06-runtime-view.md) lists them step by step.
